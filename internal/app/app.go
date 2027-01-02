package app

import (
	"archive/zip"
	"bytes"
	"context"
	"crypto/rand"
	"crypto/subtle"
	"embed"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"log"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/wailsapp/wails/v2/pkg/options"
	"github.com/wailsapp/wails/v2/pkg/runtime"

	"flashget-go/internal/companion"
	"flashget-go/internal/engine"
	"flashget-go/internal/media"
	"flashget-go/internal/scheduler"
	"flashget-go/internal/storage"
	"flashget-go/internal/system"
	"flashget-go/internal/types"
)

type App struct {
	ctx      context.Context
	cancel   context.CancelFunc
	store    *storage.Store
	mgr      *engine.Manager
	extSrv       *system.ExtensionServer
	companionSrv *companion.Server
	shutdown     *system.ShutdownCoordinator
	logPath  string
	logFile  *os.File
	extFS        embed.FS
	hasExtFS     bool
	trayIcon     []byte
	stopTray     func()
	ipcListener  net.Listener
	ipcPortPath  string
	initialArgs  []string
	quitting         atomic.Bool
	hiddenToTray     atomic.Bool
	saveDir          atomic.Value // string; cached so Emit* never re-enters mgr.mu
	companionSigMu   sync.Mutex
	lastCompanionSig string
}

func New() *App {
	return &App{
		shutdown: &system.ShutdownCoordinator{},
	}
}

func (a *App) SetExtensionFS(fsys embed.FS) {
	a.extFS = fsys
	a.hasExtFS = true
}

func (a *App) SetTrayIcon(icon []byte) {
	a.trayIcon = icon
}

type LaunchItem struct {
	Kind string `json:"kind"` // "link" | "torrent"
	URL  string `json:"url,omitempty"`
	Name string `json:"name,omitempty"`
	Data string `json:"data,omitempty"`
}

type ipcLaunchPayload struct {
	Args    []string `json:"args"`
	WorkDir string   `json:"workDir"`
}

type ipcEndpoint struct {
	Port  int    `json:"port"`
	Token string `json:"token"`
}

func instancePortFile() string {
	cfgDir, err := os.UserConfigDir()
	if err != nil || cfgDir == "" {
		cfgDir = os.TempDir()
	}
	return filepath.Join(cfgDir, "ArgonDownloadManager", "instance.port")
}

// TryForwardToRunningInstance forwards CLI args to an already-running Argon instance
// via authenticated loopback HTTP (bypassing Windows UIPI blocks on WM_COPYDATA).
func (a *App) TryForwardToRunningInstance(args []string) bool {
	raw, err := os.ReadFile(instancePortFile())
	if err != nil {
		return false
	}
	var ep ipcEndpoint
	if err := json.Unmarshal(raw, &ep); err != nil || ep.Port <= 0 || ep.Token == "" {
		return false
	}
	wd, _ := os.Getwd()
	body, _ := json.Marshal(ipcLaunchPayload{Args: args, WorkDir: wd})
	req, err := http.NewRequest(http.MethodPost, fmt.Sprintf("http://127.0.0.1:%d/open", ep.Port), bytes.NewReader(body))
	if err != nil {
		return false
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("X-Argon-Token", ep.Token)
	client := &http.Client{
		Timeout: 450 * time.Millisecond,
		Transport: &http.Transport{
			DialContext: (&net.Dialer{Timeout: 300 * time.Millisecond}).DialContext,
		},
	}
	resp, err := client.Do(req)
	if err != nil {
		return false
	}
	_ = resp.Body.Close()
	return resp.StatusCode == http.StatusOK
}

func (a *App) startInstanceIPC(appDataDir string) {
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		return
	}
	tokBytes := make([]byte, 16)
	if _, err := rand.Read(tokBytes); err != nil {
		_ = ln.Close()
		return
	}
	token := hex.EncodeToString(tokBytes)

	a.ipcListener = ln
	a.ipcPortPath = filepath.Join(appDataDir, "instance.port")
	addr := ln.Addr().(*net.TCPAddr)
	epRaw, _ := json.Marshal(ipcEndpoint{Port: addr.Port, Token: token})
	_ = os.WriteFile(a.ipcPortPath, epRaw, 0o600)

	mux := http.NewServeMux()
	mux.HandleFunc("/open", func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost {
			http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
			return
		}
		got := r.Header.Get("X-Argon-Token")
		if subtle.ConstantTimeCompare([]byte(got), []byte(token)) != 1 {
			http.Error(w, "unauthorized", http.StatusUnauthorized)
			return
		}
		var payload ipcLaunchPayload
		if err := json.NewDecoder(io.LimitReader(r.Body, 1<<20)).Decode(&payload); err != nil {
			http.Error(w, "bad request", http.StatusBadRequest)
			return
		}
		a.RestoreWindow()
		if len(payload.Args) > 0 {
			a.handleLaunchArgs(payload.Args, payload.WorkDir)
		}
		w.WriteHeader(http.StatusOK)
	})
	go func() {
		srv := &http.Server{Handler: mux}
		_ = srv.Serve(ln)
	}()
}

func (a *App) SetInitialArgs(args []string) {
	a.initialArgs = append([]string(nil), args...)
}

func (a *App) DomReady(ctx context.Context) {
	runtime.OnFileDrop(ctx, func(x, y int, paths []string) {
		a.handleLaunchArgs(paths, "")
	})
}

// ConsumePendingLaunch returns and clears any CLI arguments passed on initial startup
// so the frontend can process magnet:/http(s)/.torrent launches after settings load.
func (a *App) ConsumePendingLaunch() []LaunchItem {
	args := append([]string(nil), a.initialArgs...)
	a.initialArgs = nil
	return a.parseLaunchArgs(args, "")
}

func (a *App) OnSecondInstance(data options.SecondInstanceData) {
	a.RestoreWindow()
	if len(data.Args) > 0 {
		a.handleLaunchArgs(data.Args, data.WorkingDirectory)
	}
}

func (a *App) parseLaunchArgs(args []string, workDir string) []LaunchItem {
	var items []LaunchItem
	for _, raw := range args {
		arg := strings.Trim(strings.TrimSpace(raw), `"'`)
		if arg == "" {
			continue
		}
		lower := strings.ToLower(arg)
		if strings.HasPrefix(lower, "magnet:") || strings.HasPrefix(lower, "http://") || strings.HasPrefix(lower, "https://") {
			items = append(items, LaunchItem{Kind: "link", URL: arg})
			continue
		}
		if strings.HasSuffix(lower, ".torrent") {
			target := arg
			if !filepath.IsAbs(target) && workDir != "" {
				target = filepath.Join(workDir, target)
			}
			info, err := os.Stat(target)
			if err != nil || info.IsDir() || info.Size() > 10<<20 {
				continue
			}
			data, err := os.ReadFile(target)
			if err != nil {
				continue
			}
			items = append(items, LaunchItem{
				Kind: "torrent",
				Name: filepath.Base(target),
				Data: base64.StdEncoding.EncodeToString(data),
			})
		}
	}
	return items
}

func (a *App) handleLaunchArgs(args []string, workDir string) {
	if a.ctx == nil {
		return
	}
	items := a.parseLaunchArgs(args, workDir)
	for _, it := range items {
		a.RestoreWindow()
		if it.Kind == "link" {
			runtime.EventsEmit(a.ctx, "app:drop-link", map[string]string{"url": it.URL})
		} else if it.Kind == "torrent" {
			runtime.EventsEmit(a.ctx, "app:drop-torrent", map[string]string{
				"name": it.Name,
				"data": it.Data,
			})
		}
	}
}

func (a *App) Startup(ctx context.Context) {
	a.ctx, a.cancel = context.WithCancel(ctx)

	cfgDir, err := os.UserConfigDir()
	if err != nil || cfgDir == "" {
		cfgDir = "."
	}
	appDataDir := filepath.Join(cfgDir, "ArgonDownloadManager")
	_ = os.MkdirAll(appDataDir, 0o755)
	a.logPath = filepath.Join(appDataDir, "argon.log")
	if f, logErr := os.OpenFile(a.logPath, os.O_CREATE|os.O_WRONLY|os.O_APPEND, 0o644); logErr == nil {
		a.logFile = f
		log.SetOutput(io.MultiWriter(os.Stderr, f))
		log.Printf("Argon Download Manager started")
	}

	dbPath := filepath.Join(appDataDir, "argon.db")
	a.startInstanceIPC(appDataDir)

	store, err := storage.Open(dbPath)
	if err != nil {
		runtime.EventsEmit(ctx, "app:notice", map[string]string{
			"title":   "Database error",
			"message": err.Error(),
		})
		return
	}
	a.store = store

	cfg, err := store.LoadSettings()
	if err != nil {
		cfg = types.DefaultSettings()
	}

	mgr, err := engine.NewManager(a.ctx, store, cfg, a)
	if err != nil {
		runtime.EventsEmit(ctx, "app:notice", map[string]string{
			"title":   "Engine error",
			"message": err.Error(),
		})
		return
	}
	a.mgr = mgr
	a.mgr.StartLoops()

	a.extSrv = system.NewExtensionServer(func(reqs []types.Request) (types.AddResult, error) {
		cfg := a.mgr.Settings()
		var direct []types.Request
		handled := 0

		for _, r := range reqs {
			if !cfg.SyncCookies {
				r.Cookies = ""
				if r.Headers != "" {
					var kept []string
					for _, line := range strings.Split(r.Headers, "\n") {
						if !strings.HasPrefix(strings.ToLower(strings.TrimSpace(line)), "cookie:") {
							kept = append(kept, line)
						}
					}
					r.Headers = strings.Join(kept, "\n")
				}
			}
			if r.Dir == "" {
				r.Dir = cfg.SaveDir
			}

			if conflict, hasConflict := a.mgr.CheckConflict(r); hasConflict && r.OnDuplicate == "" {
				if a.ctx != nil {
					a.RestoreWindow()
					runtime.EventsEmit(a.ctx, "download:conflict", conflict)
				}
				handled++
				continue
			}

			if cfg.ConfirmBeforeDownload && a.ctx != nil {
				a.RestoreWindow()
				runtime.EventsEmit(a.ctx, "download:confirm", r)
				handled++
				continue
			}

			direct = append(direct, r)
		}

		var res types.AddResult
		if len(direct) > 0 {
			var err error
			res, err = a.mgr.AddDownloads(direct)
			if err != nil {
				return res, err
			}
			if res.Added > 0 && a.hiddenToTray.Load() {
				a.RestoreWindow()
			}
		}
		res.Added += handled
		return res, nil
	})
	a.extSrv.Start(cfg.ExtPort)

	a.companionSrv = companion.NewServer(companion.Callbacks{
		ListDownloads: func() []types.Download { return a.mgr.ListDownloads() },
		AddDownload: func(rawURL string) (types.AddResult, error) {
			res, err := a.mgr.AddDownloads([]types.Request{{
				URL: rawURL,
				Dir: a.mgr.Settings().SaveDir,
			}})
			return res, err
		},
		Pause:  func(id string) error { return a.mgr.PauseDownload(id) },
		Resume: func(id string) error { return a.mgr.ResumeDownload(id) },
		Delete: func(id string) error { return a.mgr.RemoveDownload(id, false) },
		GetTask: func(id string) (types.Download, bool) {
			for _, d := range a.mgr.ListDownloads() {
				if d.ID == id {
					return d, true
				}
			}
			return types.Download{}, false
		},
		SaveDir: func() string { return a.mgr.Settings().SaveDir },
		OnUpload: func(name, path string) {
			if a.ctx != nil {
				runtime.EventsEmit(a.ctx, "companion:upload", map[string]string{"name": name, "path": path})
			}
		},
		SetAutoShutdown: func(enabled bool) error {
			if a.mgr == nil {
				return errors.New("manager not initialized")
			}
			cfg := a.mgr.Settings()
			cfg.AutoShutdown = enabled
			return a.mgr.UpdateSettings(cfg)
		},
	})
	theme, accent := resolveThemeAndAccent(cfg)
	a.saveDir.Store(cfg.SaveDir)
	a.companionSrv.SetTheme(theme, accent)
	a.companionSrv.SetAutoShutdown(cfg.AutoShutdown)
	a.companionSrv.SetPinRequired(cfg.CompanionPinRequired)
	if cfg.CompanionEnabled {
		_ = a.companionSrv.SetEnabled(true, cfg.CompanionPort)
	}

	a.stopTray = system.StartTray(
		a.trayIcon,
		system.TrayCallbacks{
			OnOpen:      func() { a.RestoreWindow() },
			OnPauseAll:  func() { if a.mgr != nil { _ = a.mgr.PauseAll() } },
			OnResumeAll: func() { if a.mgr != nil { _ = a.mgr.ResumeAll() } },
			OnExit:      func() { _ = a.QuitApp() },
		},
	)

	go func() {
		if regStartup, err := system.IsLaunchAtStartup(); err == nil {
			cur := a.mgr.Settings()
			if cur.LaunchAtStartup != regStartup {
				cur.LaunchAtStartup = regStartup
				_ = a.mgr.UpdateSettings(cur)
			}
		}
	}()

	go scheduler.Run(a.ctx, scheduler.Callbacks{
		GetSettings:  func() types.Settings { return a.mgr.Settings() },
		OnStartAll:   func() { _ = a.mgr.ResumeAll() },
		OnStopAll:    func() { _ = a.mgr.PauseAll() },
		HasScheduled: func() bool { return a.mgr.HasScheduledTasks() },
		OnTick:       func(nowMs int64) { a.mgr.CheckScheduleTick(nowMs) },
	})

	go a.clipboardLoop()
	go a.startupUpdateCheck()
	go a.throttleLoop()
}

func (a *App) throttleLoop() {
	ticker := time.NewTicker(3 * time.Second)
	defer ticker.Stop()
	for {
		select {
		case <-a.ctx.Done():
			return
		case <-ticker.C:
			if a.mgr == nil {
				continue
			}
			if !a.mgr.Settings().AutoThrottle || !a.mgr.HasActiveDownloads() {
				a.mgr.ApplyAutoThrottle(false, "")
				continue
			}
			busy, reason := system.DetectBusyEnvironment()
			a.mgr.ApplyAutoThrottle(busy, reason)
		}
	}
}

func (a *App) startupUpdateCheck() {
	select {
	case <-a.ctx.Done():
		return
	case <-time.After(3 * time.Second):
	}
	info, err := system.CheckForUpdates(a.ctx, "")
	if err != nil || !info.Available {
		return
	}
	runtime.EventsEmit(a.ctx, "update:available", info)
}

func (a *App) BeforeClose(ctx context.Context) (prevent bool) {
	if a.quitting.Load() {
		return false
	}
	mode := "ask"
	if a.mgr != nil {
		cfg := a.mgr.Settings()
		mode = types.NormalizeTrayMode(cfg.TrayMode, &cfg.Tray)
	}
	switch mode {
	case "on":
		_ = a.MinimizeToTray()
		return true
	case "off":
		a.quitting.Store(true)
		return false
	default:
		if a.ctx != nil {
			runtime.EventsEmit(a.ctx, "app:close-request", nil)
		}
		return true
	}
}

func (a *App) RestoreWindow() {
	if a.ctx == nil {
		return
	}
	a.hiddenToTray.Store(false)
	runtime.WindowShow(a.ctx)
	runtime.WindowUnminimise(a.ctx)
	runtime.WindowSetAlwaysOnTop(a.ctx, true)
	runtime.WindowSetAlwaysOnTop(a.ctx, false)
}

func (a *App) MinimizeToTray() error {
	if a.ctx == nil {
		return nil
	}
	a.hiddenToTray.Store(true)
	runtime.WindowHide(a.ctx)
	return nil
}

func (a *App) QuitApp() error {
	a.quitting.Store(true)
	if a.stopTray != nil {
		a.stopTray()
		a.stopTray = nil
	}
	system.ClearTaskbarProgress()
	if a.ctx != nil {
		runtime.Quit(a.ctx)
	}
	return nil
}

func (a *App) Shutdown(ctx context.Context) {
	if a.ipcListener != nil {
		_ = a.ipcListener.Close()
		a.ipcListener = nil
	}
	if a.ipcPortPath != "" {
		_ = os.Remove(a.ipcPortPath)
		a.ipcPortPath = ""
	}
	if a.stopTray != nil {
		a.stopTray()
		a.stopTray = nil
	}
	system.ClearTaskbarProgress()
	if a.cancel != nil {
		a.cancel()
	}
	if a.shutdown != nil {
		a.shutdown.Cancel()
	}
	if a.extSrv != nil {
		a.extSrv.Stop()
	}
	if a.companionSrv != nil {
		a.companionSrv.Stop()
	}
	if a.mgr != nil {
		a.mgr.Close()
	}
	if a.store != nil {
		_ = a.store.Close()
	}
	if a.logFile != nil {
		log.Printf("Argon Download Manager shutting down")
		_ = a.logFile.Close()
		a.logFile = nil
	}
}

func (a *App) clipboardLoop() {
	ticker := time.NewTicker(1500 * time.Millisecond)
	defer ticker.Stop()

	lastClip := ""
	for {
		select {
		case <-a.ctx.Done():
			return
		case <-ticker.C:
			if a.mgr == nil || !a.mgr.Settings().Clipboard {
				continue
			}
			txt, err := runtime.ClipboardGetText(a.ctx)
			if err != nil {
				continue
			}
			txt = strings.TrimSpace(txt)
			if txt == "" || txt == lastClip || strings.ContainsAny(txt, "\r\n ") {
				continue
			}
			if system.ValidateURL(txt) == nil {
				lastClip = txt
				runtime.EventsEmit(a.ctx, "clipboard:link", map[string]string{"url": txt})
			}
		}
	}
}

/* ---------- EventEmitter implementation ---------- */

func (a *App) cachedSaveDir() string {
	if v := a.saveDir.Load(); v != nil {
		if s, ok := v.(string); ok {
			return s
		}
	}
	return ""
}

func (a *App) EmitDownloadsUpdate(list []types.Download) {
	if a.ctx != nil {
		runtime.EventsEmit(a.ctx, "downloads:update", list)
	}
	active := 0
	var downBps float64
	var sigBuilder strings.Builder
	for _, d := range list {
		if d.Status == types.StatusDownloading || d.Status == types.StatusReconnecting {
			active++
			downBps += d.Speed
		}
		sigBuilder.WriteString(d.ID)
		sigBuilder.WriteByte(':')
		sigBuilder.WriteString(d.Status)
		sigBuilder.WriteByte(';')
	}
	system.UpdateTrayHUD(active, downBps)
	system.UpdateTaskbarFromDownloads(list)
	if a.companionSrv != nil {
		sig := sigBuilder.String()
		a.companionSigMu.Lock()
		evtName := "task_updated"
		if sig != a.lastCompanionSig {
			a.lastCompanionSig = sig
			evtName = "queue_changed"
		}
		a.companionSigMu.Unlock()
		if data, err := json.Marshal(a.companionSrv.BuildTaskViewsFrom(list, a.cachedSaveDir())); err == nil {
			a.companionSrv.BroadcastEvent(evtName, data)
		}
	}
}

func (a *App) EmitDownloadCompleted(d types.Download) {
	if a.ctx != nil && a.mgr != nil {
		cfg := a.mgr.Settings()
		if system.ShouldNotify(cfg, system.NotifyComplete) {
			dlID := d.ID
			system.SendNativeNotification(a.ctx, system.NotificationRequest{
				Kind:           system.NotifyComplete,
				DownloadID:     dlID,
				Title:          "Download Complete",
				Message:        d.Name,
				ActionLabel:    "Open Folder",
				ActionID:       "open-folder",
				IncludeActions: cfg.NotifyActionsEnabled,
				OnAction: func(act string) {
					if act == "open-folder" {
						a.RestoreWindow()
						_ = a.OpenDownloadFolder(dlID)
					}
				},
			})
		}
	}
	if a.ctx != nil {
		if a.hiddenToTray.Load() {
			a.RestoreWindow()
		}
		runtime.EventsEmit(a.ctx, "download:completed", d)
	}
}

func (a *App) EmitDownloadFailed(d types.Download) {
	if a.ctx != nil && a.mgr != nil {
		cfg := a.mgr.Settings()
		if system.ShouldNotify(cfg, system.NotifyFailed) {
			dlID := d.ID
			msg := d.Name
			if d.Error != "" {
				msg += " — " + d.Error
			}
			system.SendNativeNotification(a.ctx, system.NotificationRequest{
				Kind:           system.NotifyFailed,
				DownloadID:     dlID,
				Title:          "Download Failed",
				Message:        msg,
				ActionLabel:    "Retry",
				ActionID:       "retry",
				IncludeActions: cfg.NotifyActionsEnabled,
				OnAction: func(act string) {
					if act == "retry" {
						a.RestoreWindow()
						_ = a.RetryDownload(dlID)
					}
				},
			})
		}
	}
	if a.ctx != nil {
		runtime.EventsEmit(a.ctx, "download:failed", d)
	}
}

func (a *App) EmitNotice(title, message string) {
	if a.ctx != nil {
		runtime.EventsEmit(a.ctx, "app:notice", map[string]string{"title": title, "message": message})
	}
}

func (a *App) EmitPostAction(id, status, errMsg string) {
	if a.ctx != nil {
		runtime.EventsEmit(a.ctx, "download:post-action", map[string]string{
			"id":     id,
			"status": status,
			"error":  errMsg,
		})
	}
}

func (a *App) EmitAllFinished() {
	if a.shutdown == nil || a.ctx == nil {
		return
	}
	a.shutdown.Arm(
		func(seconds int) {
			runtime.EventsEmit(a.ctx, "shutdown:warning", map[string]int{"seconds": seconds})
		},
		func() {
			runtime.EventsEmit(a.ctx, "shutdown:executed", nil)
			_ = system.ShutdownPC()
		},
	)
}

func (a *App) EmitOneTimeShutdown(enabled bool) {
	if a.ctx != nil {
		runtime.EventsEmit(a.ctx, "shutdown:once", enabled)
	}
}

func resolveThemeAndAccent(cfg types.Settings) (string, string) {
	theme := cfg.Theme
	if theme != "light" && theme != "dark" {
		theme = "dark"
	}
	accent := cfg.AccentColor
	if cfg.AccentMode == "system" {
		if sysCol, err := system.GetAccentColor(); err == nil && sysCol != "" {
			accent = sysCol
		}
	}
	if accent == "" {
		accent = "#3b6cf6"
	}
	return theme, accent
}

func (a *App) EmitSettingsUpdated(cfg types.Settings) {
	a.saveDir.Store(cfg.SaveDir)
	if a.ctx != nil {
		runtime.EventsEmit(a.ctx, "settings:updated", cfg)
	}
	if a.companionSrv != nil {
		theme, accent := resolveThemeAndAccent(cfg)
		a.companionSrv.SetTheme(theme, accent)
		a.companionSrv.SetAutoShutdown(cfg.AutoShutdown)
	}
}

func (a *App) EmitThrottleState(st types.ThrottleState) {
	if a.ctx != nil {
		runtime.EventsEmit(a.ctx, "throttle:state", st)
	}
}

func (a *App) EmitBandwidthCapWarning(pct int, monthDown int64, capGB float64) {
	if a.ctx != nil {
		runtime.EventsEmit(a.ctx, "bandwidth:cap-warning", map[string]any{
			"pct":       pct,
			"monthDown": monthDown,
			"capGB":     capGB,
		})
	}
}

/* ---------- Wails-bound API methods ---------- */

func (a *App) GetDownloads() []types.Download {
	if a.mgr == nil {
		return []types.Download{}
	}
	return a.mgr.ListDownloads()
}

func (a *App) GetSettings() types.Settings {
	if a.mgr == nil {
		return types.DefaultSettings()
	}
	return a.mgr.Settings()
}

func (a *App) GetBoostSpeed() bool {
	if a.mgr == nil {
		return false
	}
	return a.mgr.GetBoostSpeed()
}

func (a *App) SetBoostSpeed(enabled bool) error {
	if a.mgr == nil {
		return nil
	}
	return a.mgr.SetBoostSpeed(enabled)
}

func (a *App) GetBandwidthStats(rangeStr string) (types.BandwidthStats, error) {
	if a.mgr == nil {
		return types.BandwidthStats{}, nil
	}
	return a.mgr.GetBandwidthStats(rangeStr)
}

func (a *App) GetThrottleState() types.ThrottleState {
	if a.mgr == nil {
		return types.ThrottleState{}
	}
	return a.mgr.GetThrottleState()
}

func (a *App) OverrideAutoThrottle() error {
	if a.mgr != nil {
		a.mgr.OverrideAutoThrottle()
	}
	return nil
}

func (a *App) GetAppVersion() string {
	return system.CurrentVersion
}

func (a *App) CheckForUpdates() (system.UpdateInfo, error) {
	return system.CheckForUpdates(a.ctx, "")
}

func (a *App) DownloadAndInstallUpdate(assetURL string) error {
	return system.DownloadAndInstallUpdate(
		a.ctx,
		assetURL,
		func(downloaded, total int64) {
			if a.ctx != nil {
				runtime.EventsEmit(a.ctx, "update:progress", map[string]any{
					"downloaded": downloaded,
					"total":      total,
				})
			}
		},
		func() {
			_ = a.QuitApp()
		},
	)
}

func (a *App) DownloadAndInstallBundledUpdate(info system.UpdateInfo) error {
	return system.DownloadAndInstallBundledUpdate(
		a.ctx,
		info,
		func(stage string, downloaded, total int64) {
			if a.ctx != nil {
				runtime.EventsEmit(a.ctx, "update:progress", map[string]any{
					"stage":      stage,
					"downloaded": downloaded,
					"total":      total,
				})
			}
		},
		func() {
			_ = a.QuitApp()
		},
	)
}

func (a *App) GetDefaultSettings() types.Settings {
	return types.DefaultSettings()
}

func (a *App) GetSystemAccentColor() (string, error) {
	return system.GetAccentColor()
}

func (a *App) SaveSettings(next types.Settings) (types.Settings, error) {
	if a.mgr == nil {
		return next, nil
	}
	if err := a.mgr.UpdateSettings(next); err != nil {
		return a.mgr.Settings(), err
	}
	saved := a.mgr.Settings()
	if err := system.SetLaunchAtStartup(saved.LaunchAtStartup); err != nil {
		return saved, err
	}
	if a.extSrv != nil {
		a.extSrv.Start(saved.ExtPort)
	}
	return saved, nil
}

func (a *App) GetExtensionStatus() types.ExtensionStatus {
	if a.extSrv == nil {
		return types.ExtensionStatus{Connected: false, Port: 6800}
	}
	return a.extSrv.Status()
}

func (a *App) InspectSource(req types.InspectRequest) (types.InspectResult, error) {
	return a.mgr.InspectSource(a.ctx, req)
}

func (a *App) AddDownloads(reqs []types.Request) (types.AddResult, error) {
	res, err := a.mgr.AddDownloads(reqs)
	if err == nil && res.Added > 0 && a.hiddenToTray.Load() {
		a.RestoreWindow()
	}
	return res, err
}

func (a *App) PauseDownload(id string) error {
	return a.mgr.PauseDownload(id)
}

func (a *App) ResumeDownload(id string) error {
	return a.mgr.ResumeDownload(id)
}

func (a *App) PauseAll() error {
	return a.mgr.PauseAll()
}

func (a *App) ResumeAll() error {
	return a.mgr.ResumeAll()
}

func (a *App) RetryDownload(id string) error {
	return a.mgr.RetryDownload(id)
}

func (a *App) RefreshLink(id, url string) error {
	return a.mgr.RefreshTaskURL(id, url)
}

func (a *App) RefreshTaskURL(id, newURL string) error {
	return a.mgr.RefreshTaskURL(id, newURL)
}

func (a *App) ReLinkDownload(id, newURL, headers string) error {
	return a.mgr.ReLinkDownload(id, newURL, headers)
}

func (a *App) RegisterMagnetHandler() error {
	return system.RegisterMagnetHandler()
}

func (a *App) UnregisterMagnetHandler() error {
	return system.UnregisterMagnetHandler()
}

func (a *App) IsMagnetHandlerRegistered() bool {
	return system.IsMagnetHandlerRegistered()
}

func (a *App) SetCompanionEnabled(enabled bool, port int) (companion.Status, error) {
	if a.companionSrv == nil {
		return companion.Status{}, errors.New("companion server not initialized")
	}
	if err := a.companionSrv.SetEnabled(enabled, port); err != nil {
		return a.companionSrv.Status(), err
	}
	st := a.companionSrv.Status()
	if a.mgr != nil {
		cfg := a.mgr.Settings()
		cfg.CompanionEnabled = st.Enabled
		cfg.CompanionPort = st.Port
		_ = a.mgr.UpdateSettings(cfg)
	}
	return st, nil
}

func (a *App) SetCompanionPinRequired(required bool) (companion.Status, error) {
	if a.companionSrv == nil {
		return companion.Status{}, errors.New("companion server not initialized")
	}
	st := a.companionSrv.SetPinRequired(required)
	if a.mgr != nil {
		cfg := a.mgr.Settings()
		cfg.CompanionPinRequired = required
		_ = a.mgr.UpdateSettings(cfg)
	}
	return st, nil
}

func (a *App) GetCompanionStatus() companion.Status {
	if a.companionSrv == nil {
		return companion.Status{Port: companion.DefaultPort}
	}
	return a.companionSrv.Status()
}

func (a *App) RotateCompanionPIN() companion.Status {
	if a.companionSrv == nil {
		return companion.Status{Port: companion.DefaultPort}
	}
	return a.companionSrv.RotatePIN()
}

func (a *App) GetCompanionQRSVG() (string, error) {
	if a.companionSrv == nil {
		return "", errors.New("companion server not initialized")
	}
	return a.companionSrv.QRSVG()
}

func (a *App) PickAndShareCompanionFile() ([]companion.SharedFile, error) {
	if a.companionSrv == nil {
		return nil, errors.New("companion server not initialized")
	}
	path, err := runtime.OpenFileDialog(a.ctx, runtime.OpenDialogOptions{
		Title: "Select file to share with Phone Companion",
	})
	if err != nil {
		return nil, err
	}
	if strings.TrimSpace(path) == "" {
		return a.companionSrv.ListSharedFiles(), nil
	}
	return a.companionSrv.ShareFile(path)
}

func (a *App) ShareCompanionFile(path string) ([]companion.SharedFile, error) {
	if a.companionSrv == nil {
		return nil, errors.New("companion server not initialized")
	}
	return a.companionSrv.ShareFile(path)
}

func (a *App) ListCompanionSharedFiles() []companion.SharedFile {
	if a.companionSrv == nil {
		return []companion.SharedFile{}
	}
	return a.companionSrv.ListSharedFiles()
}

func (a *App) RemoveCompanionSharedFile(id string) []companion.SharedFile {
	if a.companionSrv == nil {
		return []companion.SharedFile{}
	}
	return a.companionSrv.RemoveSharedFile(id)
}

func (a *App) ListCompanionUploads() []companion.UploadedFile {
	if a.mgr == nil {
		return []companion.UploadedFile{}
	}
	return companion.ListUploadedFiles(a.mgr.Settings().SaveDir)
}

func (a *App) OpenCompanionUpload(name string) error {
	if a.mgr == nil {
		return errors.New("manager not initialized")
	}
	p, err := system.ResolveSafePath(a.mgr.Settings().SaveDir, "CompanionUploads", name)
	if err != nil {
		return err
	}
	return system.OpenFile(p)
}

func (a *App) OpenCompanionUploadFolder(name string) error {
	if a.mgr == nil {
		return errors.New("manager not initialized")
	}
	saveDir := a.mgr.Settings().SaveDir
	if strings.TrimSpace(name) == "" {
		upDir := filepath.Join(saveDir, "CompanionUploads")
		_ = os.MkdirAll(upDir, 0o755)
		return system.OpenFolder(upDir)
	}
	p, err := system.ResolveSafePath(saveDir, "CompanionUploads", name)
	if err != nil {
		return err
	}
	return system.OpenFolder(p)
}

func (a *App) DeleteCompanionUpload(name string) ([]companion.UploadedFile, error) {
	if a.mgr == nil {
		return []companion.UploadedFile{}, errors.New("manager not initialized")
	}
	saveDir := a.mgr.Settings().SaveDir
	p, err := system.ResolveSafePath(saveDir, "CompanionUploads", name)
	if err != nil {
		return companion.ListUploadedFiles(saveDir), err
	}
	if err := os.Remove(p); err != nil {
		return companion.ListUploadedFiles(saveDir), err
	}
	return companion.ListUploadedFiles(saveDir), nil
}

func (a *App) RemoveDownload(id string, deleteFiles bool) error {
	return a.mgr.RemoveDownload(id, deleteFiles)
}

func (a *App) RemoveDownloads(ids []string, deleteFiles bool) error {
	return a.mgr.RemoveDownloads(ids, deleteFiles)
}

func (a *App) PrioritizeDownload(id, direction string) error {
	return a.mgr.PrioritizeDownload(id, direction)
}

func (a *App) OpenFolder(id string) error {
	return a.OpenDownloadFolder(id)
}

func (a *App) OpenDownloadFolder(id string) error {
	_, savePath, err := a.mgr.DownloadInfoFor(id)
	if err != nil {
		return err
	}
	if _, statErr := os.Stat(savePath); statErr != nil {
		dir := filepath.Dir(savePath)
		if _, dirErr := os.Stat(dir); dirErr != nil {
			return fmt.Errorf("folder not found on disk: %s", dir)
		}
	}
	return system.OpenFolder(savePath)
}

func (a *App) OpenDownloadedFile(id string) error {
	status, savePath, err := a.mgr.DownloadInfoFor(id)
	if err != nil {
		return err
	}
	if status != types.StatusCompleted && status != types.StatusSeeding {
		return errors.New("download is not completed yet")
	}
	info, statErr := os.Stat(savePath)
	if statErr != nil {
		return fmt.Errorf("file not found on disk: %s", savePath)
	}
	if info.IsDir() {
		return system.OpenFolder(savePath)
	}
	return system.OpenFile(savePath)
}

func (a *App) OpenLogFile() error {
	if a.logPath == "" {
		return errors.New("log file path not initialized")
	}
	return system.OpenFile(a.logPath)
}

func (a *App) OpenExtensionFolder() error {
	var candidates []string
	if exe, err := os.Executable(); err == nil {
		candidates = append(candidates, filepath.Join(filepath.Dir(exe), "extension"))
	}
	if cwd, err := os.Getwd(); err == nil {
		candidates = append(candidates, filepath.Join(cwd, "extension"))
	}
	for _, dir := range candidates {
		if info, err := os.Stat(filepath.Join(dir, "manifest.json")); err == nil && !info.IsDir() {
			return system.OpenFolder(filepath.Join(dir, "manifest.json"))
		}
	}

	if a.hasExtFS {
		cfgDir, err := os.UserConfigDir()
		if err != nil || cfgDir == "" {
			cfgDir = "."
		}
		destDir := filepath.Join(cfgDir, "ArgonDownloadManager", "extension")
		if err := os.MkdirAll(destDir, 0o755); err == nil {
			_ = fs.WalkDir(a.extFS, "extension", func(p string, d fs.DirEntry, err error) error {
				if err != nil || d.IsDir() {
					return nil
				}
				rel := strings.TrimPrefix(p, "extension/")
				target := filepath.Join(destDir, filepath.FromSlash(rel))
				_ = os.MkdirAll(filepath.Dir(target), 0o755)
				if data, rErr := a.extFS.ReadFile(p); rErr == nil {
					_ = os.WriteFile(target, data, 0o644)
				}
				return nil
			})
			return system.OpenFolder(filepath.Join(destDir, "manifest.json"))
		}
	}
	return errors.New("extension folder not found")
}

func (a *App) GetExtensionZipBase64() (string, error) {
	files := []string{"manifest.json", "background.js", "popup.html", "popup.js", "icon.png"}

	var diskDir string
	var candidates []string
	if exe, err := os.Executable(); err == nil {
		candidates = append(candidates, filepath.Join(filepath.Dir(exe), "extension"))
	}
	if cwd, err := os.Getwd(); err == nil {
		candidates = append(candidates, filepath.Join(cwd, "extension"))
	}
	for _, dir := range candidates {
		if info, err := os.Stat(filepath.Join(dir, "manifest.json")); err == nil && !info.IsDir() {
			diskDir = dir
			break
		}
	}

	var buf bytes.Buffer
	zw := zip.NewWriter(&buf)
	for _, name := range files {
		var data []byte
		var err error
		if diskDir != "" {
			data, err = os.ReadFile(filepath.Join(diskDir, name))
		} else if a.hasExtFS {
			data, err = a.extFS.ReadFile("extension/" + name)
		} else {
			err = errors.New("extension assets not available")
		}
		if err != nil {
			_ = zw.Close()
			return "", err
		}
		w, err := zw.Create(name)
		if err != nil {
			_ = zw.Close()
			return "", err
		}
		if _, err := w.Write(data); err != nil {
			_ = zw.Close()
			return "", err
		}
	}
	if err := zw.Close(); err != nil {
		return "", err
	}
	return base64.StdEncoding.EncodeToString(buf.Bytes()), nil
}

func (a *App) OpenExternalURL(rawURL string) error {
	if err := system.ValidateURL(rawURL); err != nil {
		return err
	}
	if !strings.HasPrefix(strings.ToLower(rawURL), "http://") && !strings.HasPrefix(strings.ToLower(rawURL), "https://") {
		return errors.New("only http/https URLs are allowed")
	}
	runtime.BrowserOpenURL(a.ctx, rawURL)
	return nil
}

func (a *App) SelectFolder(current string) (string, error) {
	return runtime.OpenDirectoryDialog(a.ctx, runtime.OpenDialogOptions{
		Title:            "Select Download Folder",
		DefaultDirectory: current,
	})
}

func (a *App) VerifyChecksum(id, algorithm, expected string) (types.ChecksumResult, error) {
	return a.mgr.VerifyChecksum(id, algorithm, expected)
}

func (a *App) CancelShutdown() error {
	if a.shutdown != nil {
		a.shutdown.Cancel()
	}
	if a.mgr != nil {
		a.mgr.SetOneTimeShutdown(false)
	}
	return nil
}

func (a *App) SetOneTimeShutdown(enabled bool) error {
	if a.mgr != nil {
		a.mgr.SetOneTimeShutdown(enabled)
	}
	return nil
}

func (a *App) GetOneTimeShutdown() (bool, error) {
	if a.mgr == nil {
		return false, nil
	}
	return a.mgr.OneTimeShutdown(), nil
}

func (a *App) GetMediaToolStatus() media.ToolStatus {
	return media.GetMediaToolStatus(a.ctx, "")
}

func (a *App) InstallYtdlp() error {
	err := media.InstallYtdlp(a.ctx, "", func(stage string, downloaded, total int64) {
		if a.ctx != nil {
			runtime.EventsEmit(a.ctx, "media:tools-progress", map[string]any{
				"stage":      stage,
				"downloaded": downloaded,
				"total":      total,
			})
		}
	})
	if err == nil && a.ctx != nil {
		runtime.EventsEmit(a.ctx, "media:tools-updated", media.GetMediaToolStatus(a.ctx, ""))
	}
	return err
}

func (a *App) UpdateYtdlp() error {
	err := media.UpdateYtdlp(a.ctx, "", func(stage string, downloaded, total int64) {
		if a.ctx != nil {
			runtime.EventsEmit(a.ctx, "media:tools-progress", map[string]any{
				"stage":      stage,
				"downloaded": downloaded,
				"total":      total,
			})
		}
	})
	if err == nil && a.ctx != nil {
		runtime.EventsEmit(a.ctx, "media:tools-updated", media.GetMediaToolStatus(a.ctx, ""))
	}
	return err
}

func (a *App) ProbeMediaURL(rawURL string) (media.MediaProbeResult, error) {
	return media.ProbeMediaURL(a.ctx, "", rawURL)
}

func (a *App) StartMediaDownload(req media.MediaDownloadRequest) (string, error) {
	saveDir := a.cachedSaveDir()
	if saveDir == "" && a.mgr != nil {
		saveDir = a.mgr.Settings().SaveDir
	}
	outPath, err := media.DownloadMedia(a.ctx, "", saveDir, req, func(p media.MediaDownloadProgress) {
		if a.ctx != nil {
			runtime.EventsEmit(a.ctx, "media:download-progress", p)
		}
	})
	if err != nil {
		return "", err
	}
	if a.store != nil && outPath != "" {
		var sz int64
		if info, stErr := os.Stat(outPath); stErr == nil {
			sz = info.Size()
		}
		title := strings.TrimSpace(req.Title)
		if title == "" {
			title = strings.TrimSuffix(filepath.Base(outPath), filepath.Ext(outPath))
		}
		var randBuf [8]byte
		_, _ = rand.Read(randBuf[:])
		item := types.MediaHistoryItem{
			ID:            "mh-" + hex.EncodeToString(randBuf[:]),
			Title:         title,
			URL:           req.URL,
			Thumbnail:     req.Thumbnail,
			FormatLabel:   req.FormatLabel,
			FilePath:      outPath,
			FileSizeBytes: sz,
			DurationText:  req.DurationText,
			CompletedAt:   time.Now().UnixMilli(),
		}
		if err := a.store.InsertMediaHistory(item); err == nil && a.ctx != nil {
			runtime.EventsEmit(a.ctx, "media:history-updated", nil)
		}
	}
	return outPath, nil
}

func (a *App) ListMediaHistory() ([]types.MediaHistoryItem, error) {
	if a.store == nil {
		return []types.MediaHistoryItem{}, nil
	}
	return a.store.ListMediaHistory()
}

func (a *App) resolveMediaHistoryPath(it types.MediaHistoryItem) (string, error) {
	if _, stErr := os.Stat(it.FilePath); stErr == nil {
		return it.FilePath, nil
	}
	// Fallback for legacy/non-UTF8-stdout entries: match [<id>].<ext> in the same folder.
	base := filepath.Base(it.FilePath)
	if idx := strings.LastIndex(base, "["); idx >= 0 {
		suffix := base[idx:]
		dir := filepath.Dir(it.FilePath)
		if entries, err := os.ReadDir(dir); err == nil {
			for _, e := range entries {
				if !e.IsDir() && strings.HasSuffix(e.Name(), suffix) {
					resolved := filepath.Join(dir, e.Name())
					it.FilePath = resolved
					if info, iErr := e.Info(); iErr == nil {
						it.FileSizeBytes = info.Size()
					}
					if a.store != nil {
						_ = a.store.InsertMediaHistory(it)
					}
					return resolved, nil
				}
			}
		}
	}
	return "", fmt.Errorf("file no longer exists on disk: %s", base)
}

func (a *App) OpenMediaHistoryFile(id string) error {
	if a.store == nil {
		return errors.New("history store unavailable")
	}
	it, ok, err := a.store.GetMediaHistoryItem(id)
	if err != nil {
		return err
	}
	if !ok {
		return errors.New("history entry not found")
	}
	p, err := a.resolveMediaHistoryPath(it)
	if err != nil {
		return err
	}
	return system.OpenFolder(p)
}

func (a *App) PlayMediaHistoryFile(id string) error {
	if a.store == nil {
		return errors.New("history store unavailable")
	}
	it, ok, err := a.store.GetMediaHistoryItem(id)
	if err != nil {
		return err
	}
	if !ok {
		return errors.New("history entry not found")
	}
	p, err := a.resolveMediaHistoryPath(it)
	if err != nil {
		return err
	}
	return system.OpenFile(p)
}

func (a *App) DeleteMediaHistoryItem(id string, deleteFile bool) error {
	if a.store == nil {
		return nil
	}
	if deleteFile {
		if it, ok, err := a.store.GetMediaHistoryItem(id); err == nil && ok && it.FilePath != "" {
			if err := os.Remove(it.FilePath); err != nil && !errors.Is(err, os.ErrNotExist) {
				return fmt.Errorf("delete file: %w", err)
			}
		}
	}
	if err := a.store.DeleteMediaHistoryItem(id); err != nil {
		return err
	}
	if a.ctx != nil {
		runtime.EventsEmit(a.ctx, "media:history-updated", nil)
	}
	return nil
}

func (a *App) ClearMediaHistory() error {
	if a.store == nil {
		return nil
	}
	if err := a.store.ClearMediaHistory(); err != nil {
		return err
	}
	if a.ctx != nil {
		runtime.EventsEmit(a.ctx, "media:history-updated", nil)
	}
	return nil
}
