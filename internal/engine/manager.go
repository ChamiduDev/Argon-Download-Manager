package engine

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"flashget-go/internal/scheduler"
	"flashget-go/internal/storage"
	"flashget-go/internal/system"
	"flashget-go/internal/types"
)

type EventEmitter interface {
	EmitDownloadsUpdate(list []types.Download)
	EmitDownloadCompleted(d types.Download)
	EmitDownloadFailed(d types.Download)
	EmitNotice(title, message string)
	EmitAllFinished()
	EmitOneTimeShutdown(enabled bool)
	EmitSettingsUpdated(cfg types.Settings)
	EmitThrottleState(st types.ThrottleState)
	EmitBandwidthCapWarning(pct int, monthDown int64, capGB float64)
	EmitPostAction(id, status, errMsg string)
}

type Manager struct {
	mu               sync.RWMutex
	store            *storage.Store
	settings         types.Settings
	oneTimeShutdown  bool
	throttled          bool
	throttleReason     string
	throttleOverride   bool
	lastThrottleSwitch time.Time
	bwDownPending      int64
	bwUpPending      int64
	bwBoostPending   int64
	lastCapWarnDay   string
	lastCapWarnPct   int
	tasks            []*types.Download
	cancels     map[string]context.CancelFunc
	workerDone  map[string]chan struct{}
	lastBytes   map[string]int64
	lastUpBytes map[string]int64
	dirty       map[string]bool
	downLimiter *RateLimiter
	upLimiter   *RateLimiter
	torrents     *TorrentEngine
	emitter      EventEmitter
	rootCtx      context.Context
	hasActive    atomic.Bool
	hasScheduled atomic.Bool
}

func NewManager(ctx context.Context, store *storage.Store, cfg types.Settings, emitter EventEmitter) (*Manager, error) {
	if err := store.RecoverInterrupted(); err != nil {
		return nil, fmt.Errorf("recover interrupted: %w", err)
	}
	list, err := store.ListDownloads()
	if err != nil {
		return nil, fmt.Errorf("load downloads: %w", err)
	}
	ptrs := make([]*types.Download, len(list))
	for i := range list {
		d := list[i]
		ptrs[i] = &d
	}

	m := &Manager{
		store:       store,
		settings:    cfg,
		tasks:       ptrs,
		cancels:     make(map[string]context.CancelFunc),
		workerDone:  make(map[string]chan struct{}),
		lastBytes:   make(map[string]int64),
		lastUpBytes: make(map[string]int64),
		dirty:       make(map[string]bool),
		downLimiter: NewRateLimiter(cfg.DownLimit),
		upLimiter:   NewRateLimiter(cfg.UpLimit),
		torrents:    NewTorrentEngine(cfg.SaveDir),
		emitter:     emitter,
		rootCtx:     ctx,
	}
	m.mu.Lock()
	m.syncFlagsLocked()
	m.mu.Unlock()
	return m, nil
}

func (m *Manager) HasActiveDownloads() bool {
	return m.hasActive.Load()
}

func (m *Manager) HasScheduledTasks() bool {
	return m.hasScheduled.Load()
}

func (m *Manager) syncFlagsLocked() {
	active := false
	scheduled := false
	for _, t := range m.tasks {
		if t.Status == types.StatusDownloading || t.Status == types.StatusReconnecting || t.Status == types.StatusSeeding {
			active = true
		}
		if t.ScheduleMode == "day" || t.ScheduleMode == "night" || t.ScheduleAt > 0 || t.ScheduleStop > 0 {
			if t.Status == types.StatusQueued || t.Status == types.StatusDownloading || t.Status == types.StatusReconnecting {
				scheduled = true
			}
		}
	}
	if !scheduled {
		for _, r := range m.settings.BandwidthRules {
			if r.Enabled {
				scheduled = true
				break
			}
		}
	}
	m.hasActive.Store(active)
	m.hasScheduled.Store(scheduled)
}

func (m *Manager) StartLoops() {
	go m.tickerLoop()
}

func (m *Manager) Close() {
	m.mu.Lock()
	for id, cancel := range m.cancels {
		cancel()
		delete(m.cancels, id)
	}
	for _, t := range m.tasks {
		if t.Status == types.StatusDownloading || t.Status == types.StatusReconnecting {
			t.Status = types.StatusPaused
			t.Speed = 0
			t.UpSpeed = 0
			for i := range t.Packets {
				if t.Packets[i].State == types.PacketActive {
					t.Packets[i].State = types.PacketPending
				}
			}
		}
		_ = m.store.SaveProgress(t)
	}
	m.mu.Unlock()
	m.torrents.Close()
}

func (m *Manager) Settings() types.Settings {
	m.mu.RLock()
	defer m.mu.RUnlock()
	return m.settings
}

func (m *Manager) GetBoostSpeed() bool {
	m.mu.RLock()
	defer m.mu.RUnlock()
	return m.settings.BoostSpeed
}

func (m *Manager) GetBandwidthStats(rangeStr string) (types.BandwidthStats, error) {
	m.mu.RLock()
	capGB := m.settings.DataCapGB
	m.mu.RUnlock()
	return m.store.GetBandwidthStats(rangeStr, capGB)
}

func (m *Manager) GetThrottleState() types.ThrottleState {
	m.mu.RLock()
	defer m.mu.RUnlock()
	return types.ThrottleState{
		Active:     m.throttled,
		Reason:     m.throttleReason,
		Overridden: m.throttleOverride,
	}
}

func (m *Manager) ApplyAutoThrottle(busy bool, reason string) {
	m.mu.Lock()
	var emitState *types.ThrottleState
	now := time.Now()
	if !m.settings.AutoThrottle {
		if m.throttled || m.throttleOverride {
			m.throttled = false
			m.throttleReason = ""
			m.throttleOverride = false
			m.lastThrottleSwitch = now
			m.downLimiter.SetLimitKBps(m.settings.DownLimit)
			st := types.ThrottleState{}
			emitState = &st
		}
	} else if busy && !m.throttled && !m.throttleOverride && now.Sub(m.lastThrottleSwitch) >= 5*time.Second {
		limit := m.settings.ThrottleLimitKBps
		if limit <= 0 {
			limit = 512
		}
		m.throttled = true
		m.throttleReason = reason
		m.lastThrottleSwitch = now
		m.downLimiter.SetLimitKBps(limit)
		st := types.ThrottleState{Active: true, Reason: reason, Overridden: false}
		emitState = &st
	} else if !busy && (m.throttled || m.throttleOverride) && now.Sub(m.lastThrottleSwitch) >= 5*time.Second {
		m.throttled = false
		m.throttleReason = ""
		m.throttleOverride = false
		m.lastThrottleSwitch = now
		m.downLimiter.SetLimitKBps(m.settings.DownLimit)
		st := types.ThrottleState{}
		emitState = &st
	}
	m.mu.Unlock()

	if emitState != nil && m.emitter != nil {
		m.emitter.EmitThrottleState(*emitState)
	}
}

func (m *Manager) OverrideAutoThrottle() {
	m.mu.Lock()
	m.throttleOverride = true
	m.throttled = false
	m.downLimiter.SetLimitKBps(m.settings.DownLimit)
	st := types.ThrottleState{Active: false, Reason: m.throttleReason, Overridden: true}
	m.mu.Unlock()

	if m.emitter != nil {
		m.emitter.EmitThrottleState(st)
	}
}

func (m *Manager) SetBoostSpeed(enabled bool) error {
	m.mu.Lock()
	cfg := m.settings
	cfg.BoostSpeed = enabled
	if err := m.store.SaveSettings(cfg); err != nil {
		m.mu.Unlock()
		return err
	}
	m.settings = cfg
	m.mu.Unlock()

	if m.emitter != nil {
		m.emitter.EmitSettingsUpdated(cfg)
	}
	return nil
}

func (m *Manager) SetOneTimeShutdown(enabled bool) {
	m.mu.Lock()
	m.oneTimeShutdown = enabled
	m.mu.Unlock()
	if m.emitter != nil {
		m.emitter.EmitOneTimeShutdown(enabled)
	}
}

func (m *Manager) OneTimeShutdown() bool {
	m.mu.RLock()
	defer m.mu.RUnlock()
	return m.oneTimeShutdown
}

func (m *Manager) UpdateSettings(cfg types.Settings) error {
	if cfg.Segments < 1 {
		cfg.Segments = 1
	} else if cfg.Segments > 16 {
		cfg.Segments = 16
	}
	if cfg.MaxActive < 1 {
		cfg.MaxActive = 1
	} else if cfg.MaxActive > 10 {
		cfg.MaxActive = 10
	}
	if cfg.ExtPort < 1024 || cfg.ExtPort > 65535 {
		cfg.ExtPort = 6800
	}
	cfg.TrayMode = types.NormalizeTrayMode(cfg.TrayMode, &cfg.Tray)
	cfg.Tray = cfg.TrayMode == "on"
	if err := m.store.SaveSettings(cfg); err != nil {
		return err
	}

	m.mu.Lock()
	m.settings = cfg
	if !m.throttled {
		m.downLimiter.SetLimitKBps(cfg.DownLimit)
	}
	m.upLimiter.SetLimitKBps(cfg.UpLimit)
	m.promoteLocked()
	snap := m.snapshotLocked()
	m.mu.Unlock()

	if m.emitter != nil {
		m.emitter.EmitDownloadsUpdate(snap)
		m.emitter.EmitSettingsUpdated(cfg)
	}
	return nil
}

func (m *Manager) findByURLLocked(rawURL string) *types.Download {
	norm := strings.TrimSpace(rawURL)
	if norm == "" {
		return nil
	}
	for _, t := range m.tasks {
		if strings.EqualFold(strings.TrimSpace(t.URL), norm) {
			return t
		}
	}
	return nil
}

func (m *Manager) resolveTargetLocked(r types.Request) (name, cat, savePath string) {
	dir := r.Dir
	if dir == "" {
		dir = m.settings.SaveDir
	}
	name = r.Name
	if name == "" && r.TorrentName != "" {
		name = strings.TrimSuffix(r.TorrentName, filepath.Ext(r.TorrentName))
	}
	if name == "" {
		name = system.NameFromURL(r.URL)
	}
	name = system.SanitizeFilename(name)
	cat = system.CategoryFor(name)
	sub := ""
	if m.settings.Categorize {
		sub = cat
	}
	if safe, err := system.ResolveSafePath(dir, sub, name); err == nil {
		savePath = safe
	} else {
		savePath = filepath.Join(dir, system.SanitizeFilename("download"))
	}
	return name, cat, savePath
}

func (m *Manager) detectConflictLocked(r types.Request, name, savePath string) (types.DuplicateConflict, bool) {
	var existing *types.Download
	var reason string
	if t := m.findByURLLocked(r.URL); t != nil {
		existing = t
		reason = "url"
	} else if m.hasNameLocked(name) {
		for _, t := range m.tasks {
			if strings.EqualFold(t.Name, name) {
				existing = t
				break
			}
		}
		reason = "name"
	} else if _, err := os.Stat(savePath); err == nil {
		reason = "file"
	}
	if reason == "" {
		return types.DuplicateConflict{}, false
	}

	targetDir := filepath.Dir(savePath)
	suggested := system.UniqueName(name, func(cand string) bool {
		if m.hasNameLocked(cand) {
			return true
		}
		_, err := os.Stat(filepath.Join(targetDir, cand))
		return err == nil
	})
	reqCopy := r
	reqCopy.Name = name
	conflict := types.DuplicateConflict{
		Request:       reqCopy,
		SuggestedName: suggested,
		Reason:        reason,
		ExistingName:  name,
		ExistingPath:  savePath,
	}
	if existing != nil {
		conflict.ExistingID = existing.ID
		conflict.ExistingName = existing.Name
		conflict.ExistingPath = existing.SavePath
	}
	return conflict, true
}

func (m *Manager) CheckConflict(r types.Request) (types.DuplicateConflict, bool) {
	m.mu.RLock()
	defer m.mu.RUnlock()
	name, _, savePath := m.resolveTargetLocked(r)
	return m.detectConflictLocked(r, name, savePath)
}

func (m *Manager) HasURL(rawURL string) bool {
	m.mu.RLock()
	defer m.mu.RUnlock()
	return m.findByURLLocked(rawURL) != nil
}

func (m *Manager) ListDownloads() []types.Download {
	m.mu.RLock()
	defer m.mu.RUnlock()
	return m.snapshotLocked()
}

func (m *Manager) InspectSource(ctx context.Context, req types.InspectRequest) (types.InspectResult, error) {
	return m.torrents.InspectSource(ctx, req, m.Settings())
}

func (m *Manager) AddDownloads(reqs []types.Request) (types.AddResult, error) {
	m.mu.Lock()
	defer m.mu.Unlock()

	var result types.AddResult
	for _, r := range reqs {
		if r.TorrentData == "" {
			if err := system.ValidateURL(r.URL); err != nil {
				return result, err
			}
		}
		if _, err := system.ParseHeaders(r.Headers); err != nil {
			return result, err
		}
		cookies, err := system.ValidateCookies(r.Cookies)
		if err != nil {
			return result, err
		}

		dir := r.Dir
		if dir == "" {
			dir = m.settings.SaveDir
		}
		dir, err = system.ValidateDir(dir)
		if err != nil {
			return result, err
		}

		name, cat, savePath := m.resolveTargetLocked(r)
		targetDir := filepath.Dir(savePath)

		if conflict, hasConflict := m.detectConflictLocked(r, name, savePath); hasConflict {
			mode := r.OnDuplicate
			if mode == "" {
				mode = m.settings.Duplicate
			}
			switch mode {
			case "skip":
				continue
			case "ask":
				r.Name = name
				result.Duplicates = append(result.Duplicates, r)
				result.Conflicts = append(result.Conflicts, conflict)
				continue
			case "rename":
				if r.Name == "" || m.hasNameLocked(name) {
					name = conflict.SuggestedName
				}
				cat = system.CategoryFor(name)
				savePath = filepath.Join(targetDir, name)
			case "replace", "overwrite":
				if conflict.ExistingID != "" {
					if _, delErr := m.removeByIDLocked(conflict.ExistingID, true); delErr != nil {
						return result, delErr
					}
				} else {
					_ = os.Remove(savePath)
					_ = os.Remove(savePath + ".fgpart")
				}
			}
		}

		dlType := types.TypeHTTP
		if r.TorrentData != "" || strings.HasSuffix(strings.ToLower(r.URL), ".torrent") {
			dlType = types.TypeTorrent
		} else if strings.HasPrefix(strings.ToLower(r.URL), "magnet:") {
			dlType = types.TypeMagnet
		}

		segCount := r.Segments
		if segCount < 1 {
			segCount = m.settings.Segments
		}
		if segCount > 16 {
			segCount = 16
		}
		if dlType != types.TypeHTTP {
			segCount = 8
		}

		schedMode := r.ScheduleMode
		if schedMode == "" {
			if r.ScheduleAt > 0 {
				schedMode = "custom"
			} else {
				schedMode = "none"
			}
		}

		var mirrors []string
		seenMirror := map[string]bool{strings.ToLower(strings.TrimSpace(r.URL)): true}
		for _, mURL := range r.MirrorURLs {
			u := strings.TrimSpace(mURL)
			if u == "" || seenMirror[strings.ToLower(u)] {
				continue
			}
			if system.ValidateURL(u) == nil && (strings.HasPrefix(strings.ToLower(u), "http://") || strings.HasPrefix(strings.ToLower(u), "https://")) {
				seenMirror[strings.ToLower(u)] = true
				mirrors = append(mirrors, u)
			}
		}

		segs, pkts := BuildSegmentsAndPackets(segCount, r.Size)
		dl := &types.Download{
			ID:            newID(),
			SegmentCount:  segCount,
			Name:          name,
			URL:           r.URL,
			MirrorURLs:    mirrors,
			Type:          dlType,
			Category:      cat,
			Size:          r.Size,
			Status:        types.StatusQueued,
			SavePath:      savePath,
			TempPath:      savePath + ".fgpart",
			Sequential:    r.Sequential,
			AddedAt:       time.Now().UnixMilli(),
			ScheduleMode:   schedMode,
			ScheduleAt:     r.ScheduleAt,
			ScheduleStop:   r.ScheduleStop,
			VerifySHA256:   r.VerifySHA256,
			ExpectedSHA256: r.ExpectedSHA256,
			AutoExtract:    r.AutoExtract,
			PostCommand:    r.PostCommand,
			Segments:       segs,
			Packets:       pkts,
			HeadersRaw:    r.Headers,
			Cookies:       cookies,
			SelectedFiles: r.SelectedFiles,
			TorrentData:   r.TorrentData,
			TorrentName:   r.TorrentName,
		}
		if err := m.store.InsertDownload(dl); err != nil {
			return result, err
		}
		m.tasks = append([]*types.Download{dl}, m.tasks...)
		m.persistPrioritiesLocked()
		result.Added++
	}

	m.promoteLocked()
	snap := m.snapshotLocked()
	if m.emitter != nil {
		m.emitter.EmitDownloadsUpdate(snap)
	}
	return result, nil
}

func (m *Manager) PauseDownload(id string) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	defer m.syncFlagsLocked()
	t := m.findLocked(id)
	if t == nil {
		return nil
	}
	if t.Status == types.StatusSeeding {
		t.Status = types.StatusCompleted
	} else {
		t.Status = types.StatusPaused
	}
	m.stopWorkerLocked(t)
	_ = m.store.SaveProgress(t)
	m.emitSnapshotLocked()
	return nil
}

func (m *Manager) ResumeDownload(id string) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	t := m.findLocked(id)
	if t == nil {
		return nil
	}
	if t.ScheduleMode == "custom" {
		t.ScheduleMode = "none"
	}
	t.ScheduleAt = 0
	t.Error = ""
	t.Status = types.StatusQueued
	_ = m.store.UpdateDownloadMeta(t)
	m.promoteLocked()
	m.emitSnapshotLocked()
	return nil
}

func (m *Manager) PauseAll() error {
	m.mu.Lock()
	defer m.mu.Unlock()
	defer m.syncFlagsLocked()
	for _, t := range m.tasks {
		if t.Status == types.StatusDownloading || t.Status == types.StatusReconnecting || t.Status == types.StatusQueued {
			t.Status = types.StatusPaused
			m.stopWorkerLocked(t)
			_ = m.store.SaveProgress(t)
		}
	}
	m.emitSnapshotLocked()
	return nil
}

func (m *Manager) ResumeAll() error {
	m.mu.Lock()
	defer m.mu.Unlock()
	for _, t := range m.tasks {
		if t.Status == types.StatusPaused {
			if t.ScheduleMode == "custom" {
				t.ScheduleMode = "none"
			}
			t.ScheduleAt = 0
			t.Status = types.StatusQueued
			_ = m.store.UpdateDownloadMeta(t)
		}
	}
	m.promoteLocked()
	m.emitSnapshotLocked()
	return nil
}

func (m *Manager) RetryDownload(id string) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	t := m.findLocked(id)
	if t == nil {
		return nil
	}
	t.Error = ""
	t.Status = types.StatusQueued
	_ = m.store.UpdateDownloadMeta(t)
	m.promoteLocked()
	m.emitSnapshotLocked()
	return nil
}

func (m *Manager) RefreshLink(id, rawURL string) error {
	return m.ReLinkDownload(id, rawURL, "")
}

func (m *Manager) RefreshTaskURL(id, newURL string) error {
	return m.ReLinkDownload(id, newURL, "")
}

// ReLinkDownload updates a paused/failed/expired HTTP task's URL and/or custom headers
// (such as Referer or Cookie), verifies size and Range compatibility, and resumes it.
func (m *Manager) ReLinkDownload(id, newURL, headers string) error {
	newURL = strings.TrimSpace(newURL)
	headers = strings.TrimSpace(headers)

	m.mu.Lock()
	t := m.findLocked(id)
	if t == nil {
		m.mu.Unlock()
		return errors.New("download not found")
	}
	if t.Type != types.TypeHTTP {
		m.mu.Unlock()
		return errors.New("only HTTP/HTTPS downloads support link refresh")
	}
	if t.Status != types.StatusExpired && t.Status != types.StatusFailed && t.Status != types.StatusPaused {
		m.mu.Unlock()
		return fmt.Errorf("cannot refresh link while task is %s", t.Status)
	}
	if newURL == "" {
		newURL = t.URL
	}
	if err := system.ValidateURL(newURL); err != nil {
		m.mu.Unlock()
		return err
	}
	if headers != "" {
		if _, err := system.ParseHeaders(headers); err != nil {
			m.mu.Unlock()
			return err
		}
	}
	oldSize := t.Size
	oldDownloaded := t.Downloaded
	headersRaw := t.HeadersRaw
	if headers != "" {
		headersRaw = headers
	}
	cookies := t.Cookies
	m.mu.Unlock()

	probeCtx, cancel := context.WithTimeout(m.rootCtx, 15*time.Second)
	defer cancel()
	probe, err := probeHTTP(probeCtx, newURL, headersRaw, cookies)
	if err != nil {
		return fmt.Errorf("verify replacement URL: %w", err)
	}
	if oldSize > 0 && probe.Size > 0 && probe.Size != oldSize {
		return fmt.Errorf("replacement URL file size (%d bytes) does not match existing download (%d bytes)", probe.Size, oldSize)
	}
	if oldDownloaded > 0 && !probe.AcceptRanges {
		return errors.New("replacement URL does not support Range resume for partial downloads")
	}

	m.mu.Lock()
	defer m.mu.Unlock()
	t = m.findLocked(id)
	if t == nil {
		return errors.New("download not found")
	}
	if t.Status != types.StatusExpired && t.Status != types.StatusFailed && t.Status != types.StatusPaused {
		return fmt.Errorf("cannot refresh link while task is %s", t.Status)
	}
	t.URL = newURL
	if headers != "" {
		t.HeadersRaw = headers
	}
	t.ActiveMirror = ""
	t.Error = ""
	etagChanged := t.ETag != "" && probe.ETag != "" && t.ETag != probe.ETag
	if probe.ETag != "" {
		t.ETag = probe.ETag
	}
	if probe.LastModified != "" {
		t.LastModified = probe.LastModified
	}
	if etagChanged {
		t.Downloaded = 0
		if t.TempPath != "" {
			_ = os.Remove(t.TempPath)
		}
		n := t.SegmentCount
		if n < 1 {
			n = m.settings.Segments
		}
		if !probe.AcceptRanges {
			n = 1
		}
		sz := t.Size
		if probe.Size > 0 {
			sz = probe.Size
			t.Size = probe.Size
		}
		t.Segments, t.Packets = BuildSegmentsAndPackets(n, sz)
		_ = m.store.ReplaceSegmentsAndPackets(t)
	} else if t.Size <= 0 && probe.Size > 0 {
		t.Size = probe.Size
		if t.Downloaded == 0 {
			n := t.SegmentCount
			if n < 1 {
				n = m.settings.Segments
			}
			if !probe.AcceptRanges {
				n = 1
			}
			t.Segments, t.Packets = BuildSegmentsAndPackets(n, probe.Size)
			_ = m.store.ReplaceSegmentsAndPackets(t)
		}
	}
	t.Status = types.StatusQueued
	_ = m.store.UpdateDownloadMeta(t)
	m.promoteLocked()
	m.emitSnapshotLocked()
	return nil
}

func (m *Manager) removeByIDLocked(id string, deleteFiles bool) (bool, error) {
	for i, t := range m.tasks {
		if t.ID == id {
			doneCh := m.workerDone[id]
			tempPath, savePath := t.TempPath, t.SavePath
			m.stopWorkerLocked(t)
			_ = m.store.DeleteDownload(id)
			m.tasks = append(m.tasks[:i], m.tasks[i+1:]...)

			if doneCh != nil {
				m.mu.Unlock()
				select {
				case <-doneCh:
				case <-time.After(2 * time.Second):
				}
				m.mu.Lock()
			}

			var delErr error
			if deleteFiles {
				if tempPath != "" {
					if err := os.Remove(tempPath); err != nil && !os.IsNotExist(err) {
						delErr = err
					}
				}
				if savePath != "" {
					if err := os.Remove(savePath); err != nil && !os.IsNotExist(err) && delErr == nil {
						delErr = err
					}
				}
			}
			return true, delErr
		}
	}
	return false, nil
}

func (m *Manager) RemoveDownload(id string, deleteFiles bool) error {
	return m.RemoveDownloads([]string{id}, deleteFiles)
}

func (m *Manager) RemoveDownloads(ids []string, deleteFiles bool) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	removed := false
	var firstErr error
	for _, id := range ids {
		ok, err := m.removeByIDLocked(id, deleteFiles)
		if ok {
			removed = true
		}
		if err != nil && firstErr == nil {
			firstErr = err
		}
	}
	if !removed {
		return firstErr
	}
	m.persistPrioritiesLocked()
	m.promoteLocked()
	m.emitSnapshotLocked()
	return firstErr
}

func (m *Manager) PrioritizeDownload(id, direction string) error {
	m.mu.Lock()
	defer m.mu.Unlock()

	i := -1
	for idx, t := range m.tasks {
		if t.ID == id {
			i = idx
			break
		}
	}
	if i < 0 {
		return nil
	}

	switch {
	case direction == "up" && i > 0:
		m.tasks[i-1], m.tasks[i] = m.tasks[i], m.tasks[i-1]
	case direction == "down" && i < len(m.tasks)-1:
		m.tasks[i], m.tasks[i+1] = m.tasks[i+1], m.tasks[i]
	case direction == "top" && i > 0:
		item := m.tasks[i]
		copy(m.tasks[1:i+1], m.tasks[:i])
		m.tasks[0] = item
	case direction == "bottom" && i < len(m.tasks)-1:
		item := m.tasks[i]
		copy(m.tasks[i:], m.tasks[i+1:])
		m.tasks[len(m.tasks)-1] = item
	case strings.HasPrefix(direction, "before:") || strings.HasPrefix(direction, "after:"):
		parts := strings.SplitN(direction, ":", 2)
		pos, targetID := parts[0], parts[1]
		if targetID == id {
			return nil
		}
		item := m.tasks[i]
		m.tasks = append(m.tasks[:i], m.tasks[i+1:]...)
		targetIdx := -1
		for idx, t := range m.tasks {
			if t.ID == targetID {
				targetIdx = idx
				break
			}
		}
		if targetIdx < 0 {
			m.tasks = append(m.tasks[:i], append([]*types.Download{item}, m.tasks[i:]...)...)
		} else {
			insertAt := targetIdx
			if pos == "after" {
				insertAt++
			}
			m.tasks = append(m.tasks[:insertAt], append([]*types.Download{item}, m.tasks[insertAt:]...)...)
		}
	}

	m.persistPrioritiesLocked()
	m.promoteLocked()
	m.emitSnapshotLocked()
	return nil
}

func (m *Manager) VerifyChecksum(id, algo, expected string) (types.ChecksumResult, error) {
	m.mu.RLock()
	t := m.findLocked(id)
	if t == nil {
		m.mu.RUnlock()
		return types.ChecksumResult{}, errors.New("download not found")
	}
	savePath := t.SavePath
	m.mu.RUnlock()
	return VerifyFileChecksum(savePath, algo, expected)
}

func (m *Manager) SavePathFor(id string) (string, error) {
	m.mu.RLock()
	defer m.mu.RUnlock()
	t := m.findLocked(id)
	if t == nil {
		return "", errors.New("download not found")
	}
	return t.SavePath, nil
}

func (m *Manager) DownloadInfoFor(id string) (status, savePath string, err error) {
	m.mu.RLock()
	defer m.mu.RUnlock()
	t := m.findLocked(id)
	if t == nil {
		return "", "", errors.New("download not found")
	}
	return t.Status, t.SavePath, nil
}

func (m *Manager) canRunNowLocked(t *types.Download, now time.Time) bool {
	switch t.ScheduleMode {
	case "day":
		return scheduler.InTimeWindow(now, m.settings.DayStart, m.settings.DayEnd)
	case "night":
		return scheduler.InTimeWindow(now, m.settings.NightStart, m.settings.NightEnd)
	case "custom":
		return t.ScheduleAt == 0 || now.UnixMilli() >= t.ScheduleAt
	default:
		return t.ScheduleAt == 0 || now.UnixMilli() >= t.ScheduleAt
	}
}

func (m *Manager) CheckScheduleTick(nowMs int64) {
	m.mu.Lock()
	defer m.mu.Unlock()
	nowTime := time.UnixMilli(nowMs)
	changed := false
	for _, t := range m.tasks {
		if t.ScheduleStop > 0 && nowMs >= t.ScheduleStop {
			if t.Status == types.StatusDownloading || t.Status == types.StatusQueued {
				t.Status = types.StatusPaused
				m.stopWorkerLocked(t)
				changed = true
			}
			t.ScheduleStop = 0
			_ = m.store.UpdateDownloadMeta(t)
		}
		if t.Status == types.StatusDownloading && (t.ScheduleMode == "day" || t.ScheduleMode == "night") && !m.canRunNowLocked(t, nowTime) {
			t.Status = types.StatusQueued
			m.stopWorkerLocked(t)
			_ = m.store.SaveProgress(t)
			changed = true
		}
	}
	if !m.throttled {
		targetKBps := m.settings.DownLimit
		if rule, ok := scheduler.MatchBandwidthRule(m.settings.BandwidthRules, nowTime); ok {
			if rule.CapBps <= 0 {
				targetKBps = 0
			} else {
				kbps := int(rule.CapBps / 1024)
				if kbps < 1 {
					kbps = 1
				}
				targetKBps = kbps
			}
		}
		m.downLimiter.SetLimitKBps(targetKBps)
	}
	if m.promoteLocked() || changed {
		m.emitSnapshotLocked()
	}
}

func (m *Manager) tickerLoop() {
	uiTick := time.NewTicker(200 * time.Millisecond)
	defer uiTick.Stop()
	ticks := 0
	for {
		select {
		case <-m.rootCtx.Done():
			return
		case <-uiTick.C:
			ticks++
			if !m.hasActive.Load() {
				continue
			}
			m.mu.Lock()
			boost := m.settings.BoostSpeed && !m.throttled
			if !boost && ticks%2 != 0 {
				m.mu.Unlock()
				continue
			}
			dt := 0.4
			if boost {
				dt = 0.2
			}
			hasActive := false
			var dirtySnaps []*types.Download
			for _, t := range m.tasks {
				if t.Status == types.StatusDownloading || t.Status == types.StatusReconnecting || t.Status == types.StatusSeeding {
					hasActive = true
					if t.Status == types.StatusReconnecting {
						t.Speed = 0
						continue
					}
					prev := m.lastBytes[t.ID]
					deltaDown := t.Downloaded - prev
					if deltaDown < 0 {
						deltaDown = 0
					}
					inst := float64(deltaDown) / dt
					t.Speed = 0.35*inst + 0.65*t.Speed
					if t.Speed < 1 {
						t.Speed = 0
					}
					m.lastBytes[t.ID] = t.Downloaded
					m.bwDownPending += deltaDown
					if boost && t.Type == types.TypeHTTP {
						m.bwBoostPending += deltaDown
					}

					prevUp := m.lastUpBytes[t.ID]
					deltaUp := t.Uploaded - prevUp
					if deltaUp < 0 {
						deltaUp = 0
					}
					instUp := float64(deltaUp) / dt
					t.UpSpeed = 0.35*instUp + 0.65*t.UpSpeed
					m.lastUpBytes[t.ID] = t.Uploaded
					m.bwUpPending += deltaUp

					if ticks%10 == 0 && m.dirty[t.ID] {
						cp := *t
						cp.Segments = append([]types.Segment(nil), t.Segments...)
						cp.Packets = append([]types.Packet(nil), t.Packets...)
						dirtySnaps = append(dirtySnaps, &cp)
						m.dirty[t.ID] = false
					}
				}
			}
			var bwDown, bwUp, bwBoost int64
			var bwDataCap float64
			var lastCapDay string
			var lastCapPct int
			if ticks%10 == 0 && (m.bwDownPending > 0 || m.bwUpPending > 0) {
				bwDown = m.bwDownPending
				bwUp = m.bwUpPending
				bwBoost = m.bwBoostPending
				m.bwDownPending = 0
				m.bwUpPending = 0
				m.bwBoostPending = 0
				bwDataCap = m.settings.DataCapGB
				lastCapDay = m.lastCapWarnDay
				lastCapPct = m.lastCapWarnPct
			}
			var snap []types.Download
			if hasActive {
				snap = m.snapshotLocked()
			}
			m.syncFlagsLocked()
			m.mu.Unlock()

			for _, ds := range dirtySnaps {
				_ = m.store.SaveProgress(ds)
			}
			if bwDown > 0 || bwUp > 0 {
				today := time.Now().Format("2006-01-02")
				_ = m.store.AddBandwidthSample(today, bwDown, bwUp, bwBoost)
				if bwDataCap > 0 {
					if st, err := m.store.GetBandwidthStats("30d", bwDataCap); err == nil {
						if lastCapDay != today {
							lastCapDay = today
							lastCapPct = 0
						}
						var capWarnPct int
						if st.CapPct >= 100 && lastCapPct < 100 {
							lastCapPct = 100
							capWarnPct = 100
						} else if st.CapPct >= 80 && lastCapPct < 80 {
							lastCapPct = 80
							capWarnPct = 80
						}
						m.mu.Lock()
						m.lastCapWarnDay = lastCapDay
						m.lastCapWarnPct = lastCapPct
						m.mu.Unlock()
						if capWarnPct > 0 && m.emitter != nil {
							m.emitter.EmitBandwidthCapWarning(capWarnPct, st.MonthDown, bwDataCap)
						}
					}
				}
			}
			if hasActive && m.emitter != nil {
				m.emitter.EmitDownloadsUpdate(snap)
			}
		}
	}
}

func (m *Manager) promoteLocked() bool {
	defer m.syncFlagsLocked()
	nowTime := time.Now()
	changed := false
	running := 0
	for _, t := range m.tasks {
		if t.Status == types.StatusDownloading || t.Status == types.StatusReconnecting {
			running++
		}
	}
	if running > m.settings.MaxActive {
		for i := len(m.tasks) - 1; i >= 0 && running > m.settings.MaxActive; i-- {
			t := m.tasks[i]
			if t.Status == types.StatusDownloading {
				t.Status = types.StatusQueued
				m.stopWorkerLocked(t)
				_ = m.store.SaveProgress(t)
				running--
				changed = true
			}
		}
	}
	for _, t := range m.tasks {
		if running >= m.settings.MaxActive {
			break
		}
		if t.Status == types.StatusQueued && m.canRunNowLocked(t, nowTime) {
			if t.ScheduleMode == "custom" || t.ScheduleMode == "" {
				t.ScheduleAt = 0
				t.ScheduleMode = "none"
			}
			t.Status = types.StatusDownloading
			m.startWorkerLocked(t)
			running++
			changed = true
		}
	}
	return changed
}

func (m *Manager) startWorkerLocked(t *types.Download) {
	if _, exists := m.cancels[t.ID]; exists {
		return
	}
	ctx, cancel := context.WithCancel(m.rootCtx)
	doneCh := make(chan struct{})
	m.cancels[t.ID] = cancel
	m.workerDone[t.ID] = doneCh
	m.lastBytes[t.ID] = t.Downloaded
	m.lastUpBytes[t.ID] = t.Uploaded

	dlCopy := *t
	dlCopy.Segments = append([]types.Segment(nil), t.Segments...)
	dlCopy.Packets = append([]types.Packet(nil), t.Packets...)
	segCount := t.SegmentCount
	if segCount < 1 {
		segCount = len(t.Segments)
	}
	if segCount < 1 {
		segCount = m.settings.Segments
	}
	cfg := m.settings

	go func() {
		defer func() {
			m.mu.Lock()
			if m.workerDone[dlCopy.ID] == doneCh {
				delete(m.workerDone, dlCopy.ID)
			}
			m.mu.Unlock()
			close(doneCh)
		}()
		var err error
		if dlCopy.Type == types.TypeHTTP {
			hooks := HTTPHooks{
				OnMeta: func(size int64, etag, lastMod, resolvedName string, segs []types.Segment, pkts []types.Packet) {
					m.mu.Lock()
					if cur := m.findLocked(dlCopy.ID); cur != nil {
						if resolvedName != "" && resolvedName != cur.Name {
							unique := system.UniqueName(resolvedName, func(cand string) bool {
								for _, x := range m.tasks {
									if x.ID != cur.ID && strings.EqualFold(x.Name, cand) {
										return true
									}
								}
								return false
							})
							dir := filepath.Dir(cur.SavePath)
							cur.Name = unique
							cur.Category = system.CategoryFor(unique)
							cur.SavePath = filepath.Join(dir, unique)
							cur.TempPath = cur.SavePath + ".fgpart"
						}
						cur.Size = size
						cur.ETag = etag
						cur.LastModified = lastMod
						cur.Segments = segs
						cur.Packets = pkts
						var doneSum int64
						for _, s := range segs {
							doneSum += int64(s.Done)
						}
						cur.Downloaded = doneSum
						_ = m.store.UpdateDownloadMeta(cur)
						_ = m.store.ReplaceSegmentsAndPackets(cur)
					}
					m.mu.Unlock()
				},
				OnProgress: func(segIdx int, delta int64) {
					m.mu.Lock()
					if cur := m.findLocked(dlCopy.ID); cur != nil && segIdx < len(cur.Segments) {
						if cur.Status == types.StatusReconnecting {
							cur.Status = types.StatusDownloading
							cur.Error = ""
						}
						cur.Segments[segIdx].Done += float64(delta)
						cur.Downloaded += delta
						SyncSegmentPackets(cur.Packets, segIdx, int64(cur.Segments[segIdx].Done), true)
						m.dirty[cur.ID] = true
					}
					m.mu.Unlock()
				},
				OnReconnect: func(attempt int, reason string) {
					m.mu.Lock()
					if cur := m.findLocked(dlCopy.ID); cur != nil {
						cur.Status = types.StatusReconnecting
						cur.Speed = 0
						cur.Error = fmt.Sprintf("Reconnecting (%d): %s", attempt, reason)
						_ = m.store.SaveProgress(cur)
						m.emitSnapshotLocked()
					}
					m.mu.Unlock()
				},
				OnMirrorSwitch: func(activeURL string) {
					m.mu.Lock()
					if cur := m.findLocked(dlCopy.ID); cur != nil {
						cur.ActiveMirror = activeURL
						m.emitSnapshotLocked()
					}
					m.mu.Unlock()
				},
			}
			if cfg.BoostSpeed && !m.throttled {
				err = runBoostHTTPDownload(ctx, &dlCopy, m.downLimiter, hooks)
			} else {
				err = runHTTPDownload(ctx, &dlCopy, segCount, m.downLimiter, hooks)
			}
		} else {
			err = m.torrents.RunDownload(ctx, &dlCopy, cfg, TorrentHooks{
				OnMeta: func(infoHash string, totalSize int64, segs []types.Segment, pkts []types.Packet) {
					m.mu.Lock()
					if cur := m.findLocked(dlCopy.ID); cur != nil {
						cur.InfoHash = infoHash
						cur.Size = totalSize
						cur.Segments = segs
						cur.Packets = pkts
						_ = m.store.ReplaceSegmentsAndPackets(cur)
					}
					m.mu.Unlock()
				},
				OnProgress: func(downloaded, uploaded int64, seeds, peers int, segDone []int64) {
					m.mu.Lock()
					if cur := m.findLocked(dlCopy.ID); cur != nil {
						cur.Downloaded = downloaded
						cur.Uploaded = uploaded
						cur.Seeds = seeds
						cur.Peers = peers
						for i, dBytes := range segDone {
							if i < len(cur.Segments) {
								cur.Segments[i].Done = float64(dBytes)
								SyncSegmentPackets(cur.Packets, i, dBytes, true)
							}
						}
						m.dirty[cur.ID] = true
					}
					m.mu.Unlock()
				},
			})
		}
		m.onWorkerDone(dlCopy.ID, err)
	}()
}

func (m *Manager) onWorkerDone(id string, err error) {
	m.mu.Lock()
	delete(m.cancels, id)
	t := m.findLocked(id)
	if t == nil {
		m.mu.Unlock()
		return
	}

	if errors.Is(err, context.Canceled) {
		m.stopWorkerLocked(t)
		_ = m.store.SaveProgress(t)
		m.emitSnapshotLocked()
		m.mu.Unlock()
		return
	}

	var completed *types.Download
	var failed *types.Download
	if err != nil {
		var exp *LinkExpiredError
		var pauseErr *TransientPauseError
		if errors.As(err, &exp) {
			t.Status = types.StatusExpired
		} else if errors.As(err, &pauseErr) {
			t.Status = types.StatusPaused
		} else {
			t.Status = types.StatusFailed
		}
		t.Error = err.Error()
		m.stopWorkerLocked(t)
		if t.Status == types.StatusFailed || t.Status == types.StatusExpired {
			cp := *t
			failed = &cp
		}
	} else {
		if t.Size <= 0 && t.Downloaded > 0 {
			t.Size = t.Downloaded
			if len(t.Segments) > 0 {
				t.Segments[0].Size = float64(t.Downloaded)
				t.Segments[0].Done = float64(t.Downloaded)
			}
			if len(t.Packets) > 0 {
				t.Packets[0].Size = t.Downloaded
				t.Packets[0].Done = t.Downloaded
				t.Packets[0].State = types.PacketDone
			}
			_ = m.store.ReplaceSegmentsAndPackets(t)
		}
		for i := range t.Segments {
			t.Segments[i].Done = t.Segments[i].Size
		}
		for i := range t.Packets {
			t.Packets[i].Done = t.Packets[i].Size
			t.Packets[i].State = types.PacketDone
		}
		if t.Size > 0 {
			t.Downloaded = t.Size
		}
		t.Speed = 0
		t.UpSpeed = 0
		t.Error = ""
		t.Status = types.StatusCompleted
		cp := *t
		completed = &cp
	}

	// Scrub sensitive session cookies/headers once a task finishes so they aren't persisted long-term.
	if t.Status == types.StatusCompleted {
		t.Cookies = ""
		if t.HeadersRaw != "" {
			var kept []string
			for _, line := range strings.Split(t.HeadersRaw, "\n") {
				if !strings.HasPrefix(strings.ToLower(strings.TrimSpace(line)), "cookie:") {
					kept = append(kept, line)
				}
			}
			t.HeadersRaw = strings.Join(kept, "\n")
		}
		_ = m.store.UpdateDownloadMeta(t)
	}

	_ = m.store.SaveProgress(t)
	m.promoteLocked()

	allDone := true
	for _, x := range m.tasks {
		if x.Status == types.StatusDownloading || x.Status == types.StatusQueued {
			allDone = false
			break
		}
	}
	shouldShutdown := completed != nil && (m.settings.AutoShutdown || m.oneTimeShutdown) && allDone
	resetOnce := false
	if shouldShutdown && m.oneTimeShutdown {
		m.oneTimeShutdown = false
		resetOnce = true
	}
	defaultsCopy := m.settings
	snap := m.snapshotLocked()
	m.mu.Unlock()

	if completed != nil && (completed.VerifySHA256 || completed.AutoExtract || completed.PostCommand != "" ||
		defaultsCopy.DefaultVerifySHA256 || defaultsCopy.DefaultAutoExtract || defaultsCopy.DefaultPostCommand != "") {
		go func(dl types.Download, defs types.Settings) {
			statusMsg, postErr := RunPostDownloadActions(m.rootCtx, &dl, defs)
			errMsg := ""
			if postErr != nil {
				errMsg = postErr.Error()
				if statusMsg != "" {
					statusMsg += "; " + errMsg
				} else {
					statusMsg = errMsg
				}
			}
			m.mu.Lock()
			if cur := m.findLocked(dl.ID); cur != nil {
				cur.PostActionStatus = statusMsg
				_ = m.store.UpdateDownloadMeta(cur)
				m.emitSnapshotLocked()
			}
			m.mu.Unlock()
			m.emitter.EmitPostAction(dl.ID, statusMsg, errMsg)
		}(*completed, defaultsCopy)
	}

	if m.emitter != nil {
		if completed != nil {
			m.emitter.EmitDownloadCompleted(*completed)
		}
		if failed != nil {
			m.emitter.EmitDownloadFailed(*failed)
		}
		m.emitter.EmitDownloadsUpdate(snap)
		if resetOnce {
			m.emitter.EmitOneTimeShutdown(false)
		}
		if shouldShutdown {
			m.emitter.EmitAllFinished()
		}
	}
}

func (m *Manager) stopWorkerLocked(t *types.Download) {
	if cancel, ok := m.cancels[t.ID]; ok {
		cancel()
		delete(m.cancels, t.ID)
	}
	t.Speed = 0
	t.UpSpeed = 0
	for i := range t.Packets {
		if t.Packets[i].State == types.PacketActive {
			t.Packets[i].State = types.PacketPending
		}
	}
}

func (m *Manager) findLocked(id string) *types.Download {
	for _, t := range m.tasks {
		if t.ID == id {
			return t
		}
	}
	return nil
}

func (m *Manager) hasNameLocked(name string) bool {
	for _, t := range m.tasks {
		if strings.EqualFold(t.Name, name) {
			return true
		}
	}
	return false
}

func (m *Manager) removeByNameLocked(name string) {
	for i, t := range m.tasks {
		if strings.EqualFold(t.Name, name) {
			m.stopWorkerLocked(t)
			_ = m.store.DeleteDownload(t.ID)
			m.tasks = append(m.tasks[:i], m.tasks[i+1:]...)
			return
		}
	}
}

func (m *Manager) persistPrioritiesLocked() {
	ids := make([]string, len(m.tasks))
	for i, t := range m.tasks {
		t.Priority = i
		ids[i] = t.ID
	}
	_ = m.store.UpdatePriorities(ids)
}

func (m *Manager) snapshotLocked() []types.Download {
	out := make([]types.Download, len(m.tasks))
	for i, t := range m.tasks {
		cp := *t
		cp.Segments = append([]types.Segment(nil), t.Segments...)
		cp.Packets = append([]types.Packet(nil), t.Packets...)
		out[i] = cp
	}
	return out
}

func (m *Manager) emitSnapshotLocked() {
	if m.emitter == nil {
		return
	}
	snap := m.snapshotLocked()
	go m.emitter.EmitDownloadsUpdate(snap)
}

func newID() string {
	var b [8]byte
	_, _ = rand.Read(b[:])
	return "d-" + hex.EncodeToString(b[:])
}
