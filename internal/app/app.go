package app

import (
	"context"
	"errors"
	"io"
	"log"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/wailsapp/wails/v2/pkg/runtime"

	"flashget-go/internal/engine"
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
	extSrv   *system.ExtensionServer
	shutdown *system.ShutdownCoordinator
	logPath  string
	logFile  *os.File
}

func New() *App {
	return &App{
		shutdown: &system.ShutdownCoordinator{},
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
		return a.mgr.AddDownloads(reqs)
	})
	a.extSrv.Start(cfg.ExtPort)

	go scheduler.Run(a.ctx, scheduler.Callbacks{
		GetSettings: func() types.Settings { return a.mgr.Settings() },
		OnStartAll:  func() { _ = a.mgr.ResumeAll() },
		OnStopAll:   func() { _ = a.mgr.PauseAll() },
		OnTick:      func(nowMs int64) { a.mgr.CheckScheduleTick(nowMs) },
	})

	go a.clipboardLoop()
}

func (a *App) Shutdown(ctx context.Context) {
	if a.cancel != nil {
		a.cancel()
	}
	if a.shutdown != nil {
		a.shutdown.Cancel()
	}
	if a.extSrv != nil {
		a.extSrv.Stop()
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

func (a *App) EmitDownloadsUpdate(list []types.Download) {
	if a.ctx != nil {
		runtime.EventsEmit(a.ctx, "downloads:update", list)
	}
}

func (a *App) EmitDownloadCompleted(d types.Download) {
	if a.ctx != nil {
		runtime.EventsEmit(a.ctx, "download:completed", d)
	}
}

func (a *App) EmitNotice(title, message string) {
	if a.ctx != nil {
		runtime.EventsEmit(a.ctx, "app:notice", map[string]string{"title": title, "message": message})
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
	return a.mgr.AddDownloads(reqs)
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
	return a.mgr.RefreshLink(id, url)
}

func (a *App) RemoveDownload(id string, deleteFiles bool) error {
	return a.mgr.RemoveDownload(id, deleteFiles)
}

func (a *App) PrioritizeDownload(id, direction string) error {
	return a.mgr.PrioritizeDownload(id, direction)
}

func (a *App) OpenFolder(id string) error {
	path, err := a.mgr.SavePathFor(id)
	if err != nil {
		return err
	}
	return system.OpenFolder(path)
}

func (a *App) OpenLogFile() error {
	if a.logPath == "" {
		return errors.New("log file path not initialized")
	}
	return system.OpenFile(a.logPath)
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
