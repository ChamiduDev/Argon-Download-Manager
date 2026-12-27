package engine

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"

	"flashget-go/internal/storage"
	"flashget-go/internal/types"
)

type noopEmitter struct{}

func (noopEmitter) EmitDownloadsUpdate([]types.Download) {}
func (noopEmitter) EmitDownloadCompleted(types.Download) {}
func (noopEmitter) EmitDownloadFailed(types.Download)    {}
func (noopEmitter) EmitNotice(string, string)            {}
func (noopEmitter) EmitAllFinished()                     {}
func (noopEmitter) EmitOneTimeShutdown(bool)             {}
func (noopEmitter) EmitSettingsUpdated(types.Settings)                   {}
func (noopEmitter) EmitThrottleState(types.ThrottleState)                {}
func (noopEmitter) EmitBandwidthCapWarning(int, int64, float64)          {}
func (noopEmitter) EmitPostAction(string, string, string)                {}

func TestManagerMultiSegmentHTTPAndPriority(t *testing.T) {
	payload := bytes.Repeat([]byte("FlashGetGoPayload-0123456789ABCDEF"), 4096) // ~131 KB
	sum := sha256.Sum256(payload)
	expectedHash := hex.EncodeToString(sum[:])

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/expired.bin" {
			http.Error(w, "expired", http.StatusForbidden)
			return
		}
		if r.URL.Path == "/presigned.bin" && r.Method == http.MethodHead {
			http.Error(w, "SignatureDoesNotMatch", http.StatusForbidden)
			return
		}
		if r.URL.Path == "/image-noext" {
			imgBytes := []byte("RIFF\x00\x00\x00\x00WEBPVP8 ")
			w.Header().Set("Content-Type", "image/webp")
			w.Header().Set("Content-Length", strconv.Itoa(len(imgBytes)))
			w.WriteHeader(http.StatusOK)
			if r.Method != http.MethodHead {
				_, _ = w.Write(imgBytes)
			}
			return
		}
		w.Header().Set("Accept-Ranges", "bytes")
		w.Header().Set("ETag", `"v1"`)
		if r.Method == http.MethodHead {
			w.Header().Set("Content-Length", strconv.Itoa(len(payload)))
			w.WriteHeader(http.StatusOK)
			return
		}
		rng := r.Header.Get("Range")
		if strings.HasPrefix(rng, "bytes=") {
			parts := strings.SplitN(strings.TrimPrefix(rng, "bytes="), "-", 2)
			start, _ := strconv.ParseInt(parts[0], 10, 64)
			end := int64(len(payload) - 1)
			if parts[1] != "" {
				end, _ = strconv.ParseInt(parts[1], 10, 64)
			}
			if end >= int64(len(payload)) {
				end = int64(len(payload) - 1)
			}
			w.Header().Set("Content-Range", fmt.Sprintf("bytes %d-%d/%d", start, end, len(payload)))
			w.Header().Set("Content-Length", strconv.FormatInt(end-start+1, 10))
			w.WriteHeader(http.StatusPartialContent)
			_, _ = w.Write(payload[start : end+1])
			return
		}
		w.Header().Set("Content-Length", strconv.Itoa(len(payload)))
		_, _ = w.Write(payload)
	}))
	defer srv.Close()

	tmpDir := t.TempDir()
	store, err := storage.Open(":memory:")
	if err != nil {
		t.Fatalf("open store: %v", err)
	}
	defer store.Close()

	cfg := types.DefaultSettings()
	cfg.SaveDir = tmpDir
	cfg.Segments = 4
	cfg.MaxActive = 2

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	mgr, err := NewManager(ctx, store, cfg, noopEmitter{})
	if err != nil {
		t.Fatalf("new manager: %v", err)
	}
	defer mgr.Close()

	// Add a scheduled download (should stay queued) + an active HTTP download.
	future := time.Now().Add(1 * time.Hour).UnixMilli()
	res, err := mgr.AddDownloads([]types.Request{
		{URL: srv.URL + "/test.bin", Dir: tmpDir, Segments: 4},
		{URL: srv.URL + "/later.bin", Dir: tmpDir, Segments: 4, ScheduleAt: future},
	})
	if err != nil || res.Added != 2 {
		t.Fatalf("add downloads failed: res=%+v err=%v", res, err)
	}

	// Wait for test.bin to complete.
	deadline := time.Now().Add(10 * time.Second)
	var testID, laterID string
	for time.Now().Before(deadline) {
		list := mgr.ListDownloads()
		for _, d := range list {
			if d.Name == "test.bin" {
				testID = d.ID
			}
			if d.Name == "later.bin" {
				laterID = d.ID
			}
		}
		var done bool
		for _, d := range list {
			if d.ID == testID && d.Status == types.StatusCompleted {
				done = true
			}
		}
		if done {
			break
		}
		time.Sleep(50 * time.Millisecond)
	}

	chk, err := mgr.VerifyChecksum(testID, "sha256", expectedHash)
	if err != nil || chk.Match == nil || !*chk.Match {
		t.Fatalf("checksum mismatch: %+v err=%v", chk, err)
	}
	if _, err := os.Stat(filepath.Join(tmpDir, "test.bin")); err != nil {
		t.Fatalf("expected output file on disk: %v", err)
	}

	// Verify scheduled item stayed queued and drag-drop priority reordering works.
	list := mgr.ListDownloads()
	if list[0].ID != laterID || list[0].Status != types.StatusQueued {
		t.Fatalf("expected later.bin first and queued, got %+v", list[0])
	}
	if err := mgr.PrioritizeDownload(laterID, "after:"+testID); err != nil {
		t.Fatalf("prioritize failed: %v", err)
	}
	list = mgr.ListDownloads()
	if list[1].ID != laterID {
		t.Fatalf("expected later.bin moved after test.bin, got %+v", list)
	}

	// Verify presigned-style URL (403 on HEAD, 206 on GET) succeeds, and true 403 on GET marks expired.
	if _, err := mgr.AddDownloads([]types.Request{
		{URL: srv.URL + "/presigned.bin?X-Amz-Algorithm=AWS4-HMAC-SHA256&X-Amz-Signature=abc", Dir: tmpDir, Segments: 4},
		{URL: srv.URL + "/expired.bin", Dir: tmpDir, Segments: 4},
	}); err != nil {
		t.Fatalf("add presigned/expired failed: %v", err)
	}
	deadline2 := time.Now().Add(10 * time.Second)
	for time.Now().Before(deadline2) {
		var preDone, expDone bool
		for _, d := range mgr.ListDownloads() {
			if strings.HasPrefix(d.Name, "presigned.bin") && d.Status == types.StatusCompleted {
				preDone = true
			}
			if d.Name == "expired.bin" && d.Status == types.StatusExpired {
				expDone = true
			}
		}
		if preDone && expDone {
			break
		}
		time.Sleep(50 * time.Millisecond)
	}
	var preStatus, expStatus string
	for _, d := range mgr.ListDownloads() {
		if strings.HasPrefix(d.Name, "presigned.bin") {
			preStatus = d.Status
		}
		if d.Name == "expired.bin" {
			expStatus = d.Status
		}
	}
	if preStatus != types.StatusCompleted || expStatus != types.StatusExpired {
		t.Fatalf("unexpected presigned/expired statuses: presigned=%s expired=%s", preStatus, expStatus)
	}

	// Verify extensionless image URL resolves .webp from Content-Type.
	if _, err := mgr.AddDownloads([]types.Request{{URL: srv.URL + "/image-noext", Dir: tmpDir, Segments: 1}}); err != nil {
		t.Fatalf("add image-noext failed: %v", err)
	}
	deadline3 := time.Now().Add(10 * time.Second)
	var imgItem *types.Download
	for time.Now().Before(deadline3) {
		for _, d := range mgr.ListDownloads() {
			if strings.HasPrefix(d.Name, "image-noext") && d.Status == types.StatusCompleted {
				cp := d
				imgItem = &cp
				break
			}
		}
		if imgItem != nil {
			break
		}
		time.Sleep(50 * time.Millisecond)
	}
	if imgItem == nil || filepath.Ext(imgItem.Name) != ".webp" {
		t.Fatalf("expected image-noext.webp completed, got %+v", imgItem)
	}
	if _, err := os.Stat(filepath.Join(tmpDir, imgItem.Name)); err != nil {
		t.Fatalf("expected %s on disk: %v", imgItem.Name, err)
	}
}

func TestBoostSpeedDownloadAndFallback(t *testing.T) {
	// 2.5 MB payload so work-stealing (>= 1 MB split) and 512 KB buffered writes are exercised.
	payload := bytes.Repeat([]byte("BoostSpeedPayload-0123456789ABCD"), 80*1024)
	sum := sha256.Sum256(payload)
	expectedHash := hex.EncodeToString(sum[:])

	var rateLimitOnce int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/ratelimit.bin" && r.Method == http.MethodGet && r.Header.Get("Range") != "bytes=0-0" {
			if rateLimitOnce == 0 {
				rateLimitOnce = 1
				http.Error(w, "too many requests", http.StatusTooManyRequests)
				return
			}
		}
		w.Header().Set("Accept-Ranges", "bytes")
		w.Header().Set("ETag", `"boost-v1"`)
		if r.Method == http.MethodHead {
			w.Header().Set("Content-Length", strconv.Itoa(len(payload)))
			w.WriteHeader(http.StatusOK)
			return
		}
		rng := r.Header.Get("Range")
		if strings.HasPrefix(rng, "bytes=") {
			parts := strings.SplitN(strings.TrimPrefix(rng, "bytes="), "-", 2)
			start, _ := strconv.ParseInt(parts[0], 10, 64)
			end := int64(len(payload) - 1)
			if parts[1] != "" {
				end, _ = strconv.ParseInt(parts[1], 10, 64)
			}
			if end >= int64(len(payload)) {
				end = int64(len(payload) - 1)
			}
			w.Header().Set("Content-Range", fmt.Sprintf("bytes %d-%d/%d", start, end, len(payload)))
			w.Header().Set("Content-Length", strconv.FormatInt(end-start+1, 10))
			w.WriteHeader(http.StatusPartialContent)
			_, _ = w.Write(payload[start : end+1])
			return
		}
		w.Header().Set("Content-Length", strconv.Itoa(len(payload)))
		_, _ = w.Write(payload)
	}))
	defer srv.Close()

	tmpDir := t.TempDir()
	store, err := storage.Open(":memory:")
	if err != nil {
		t.Fatalf("open store: %v", err)
	}
	defer store.Close()

	cfg := types.DefaultSettings()
	cfg.SaveDir = tmpDir
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	mgr, err := NewManager(ctx, store, cfg, noopEmitter{})
	if err != nil {
		t.Fatalf("new manager: %v", err)
	}
	defer mgr.Close()

	if mgr.GetBoostSpeed() {
		t.Fatalf("expected boostSpeed default false")
	}
	if err := mgr.SetBoostSpeed(true); err != nil || !mgr.GetBoostSpeed() {
		t.Fatalf("SetBoostSpeed(true) failed: err=%v, got=%v", err, mgr.GetBoostSpeed())
	}

	if _, err := mgr.AddDownloads([]types.Request{
		{URL: srv.URL + "/boost.bin", Dir: tmpDir},
		{URL: srv.URL + "/ratelimit.bin", Dir: tmpDir},
	}); err != nil {
		t.Fatalf("add downloads failed: %v", err)
	}

	deadline := time.Now().Add(15 * time.Second)
	var boostID, rlID string
	for time.Now().Before(deadline) {
		var bDone, rDone bool
		for _, d := range mgr.ListDownloads() {
			if d.Name == "boost.bin" {
				boostID = d.ID
				bDone = d.Status == types.StatusCompleted
			}
			if d.Name == "ratelimit.bin" {
				rlID = d.ID
				rDone = d.Status == types.StatusCompleted
			}
		}
		if bDone && rDone {
			break
		}
		time.Sleep(50 * time.Millisecond)
	}

	for _, id := range []string{boostID, rlID} {
		chk, err := mgr.VerifyChecksum(id, "sha256", expectedHash)
		if err != nil || chk.Match == nil || !*chk.Match {
			t.Fatalf("checksum mismatch for %s: %+v err=%v", id, chk, err)
		}
	}

	// Verify duplicate conflict detection (rename vs replace) and bulk RemoveDownloads.
	conflict, ok := mgr.CheckConflict(types.Request{URL: srv.URL + "/boost.bin", Dir: tmpDir})
	if !ok || conflict.Reason != "url" || conflict.SuggestedName != "boost (1).bin" {
		t.Fatalf("expected url conflict with boost (1).bin, got ok=%v conflict=%+v", ok, conflict)
	}
	resRen, err := mgr.AddDownloads([]types.Request{{URL: srv.URL + "/boost.bin", Dir: tmpDir, Name: "custom-boost.bin", OnDuplicate: "rename"}})
	if err != nil || resRen.Added != 1 {
		t.Fatalf("expected rename add=1, got res=%+v err=%v", resRen, err)
	}
	if err := mgr.RemoveDownloads([]string{boostID, rlID}, false); err != nil {
		t.Fatalf("RemoveDownloads failed: %v", err)
	}
	for _, d := range mgr.ListDownloads() {
		if d.ID == boostID || d.ID == rlID {
			t.Fatalf("expected %s to be deleted", d.ID)
		}
	}
}

func TestHTTPReconnectPreservesProgress(t *testing.T) {
	// Speed up backoffs for unit test.
	origBackoffs := reconnectBackoffs
	reconnectBackoffs = []time.Duration{0, 20 * time.Millisecond, 40 * time.Millisecond}
	defer func() { reconnectBackoffs = origBackoffs }()

	payload := bytes.Repeat([]byte("ReconnectPayload-0123456789ABCDE"), 2048) // 64 KB
	sum := sha256.Sum256(payload)
	expectedHash := hex.EncodeToString(sum[:])

	var drops int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Accept-Ranges", "bytes")
		w.Header().Set("ETag", `"reconn-v1"`)
		if r.Method == http.MethodHead {
			w.Header().Set("Content-Length", strconv.Itoa(len(payload)))
			w.WriteHeader(http.StatusOK)
			return
		}
		rng := r.Header.Get("Range")
		if strings.HasPrefix(rng, "bytes=") {
			parts := strings.SplitN(strings.TrimPrefix(rng, "bytes="), "-", 2)
			start, _ := strconv.ParseInt(parts[0], 10, 64)
			end := int64(len(payload) - 1)
			if parts[1] != "" {
				end, _ = strconv.ParseInt(parts[1], 10, 64)
			}
			if end >= int64(len(payload)) {
				end = int64(len(payload) - 1)
			}
			// Drop connection mid-stream on first range request after writing half.
			if r.Header.Get("Range") != "bytes=0-0" && drops == 0 {
				drops = 1
				w.Header().Set("Content-Range", fmt.Sprintf("bytes %d-%d/%d", start, end, len(payload)))
				w.Header().Set("Content-Length", strconv.FormatInt(end-start+1, 10))
				w.WriteHeader(http.StatusPartialContent)
				half := start + (end-start+1)/2
				_, _ = w.Write(payload[start:half])
				if fl, ok := w.(http.Flusher); ok {
					fl.Flush()
				}
				return // closes early -> unexpected EOF!
			}
			w.Header().Set("Content-Range", fmt.Sprintf("bytes %d-%d/%d", start, end, len(payload)))
			w.Header().Set("Content-Length", strconv.FormatInt(end-start+1, 10))
			w.WriteHeader(http.StatusPartialContent)
			_, _ = w.Write(payload[start : end+1])
			return
		}
		w.Header().Set("Content-Length", strconv.Itoa(len(payload)))
		_, _ = w.Write(payload)
	}))
	defer srv.Close()

	tmpDir := t.TempDir()
	store, err := storage.Open(":memory:")
	if err != nil {
		t.Fatalf("open store: %v", err)
	}
	defer store.Close()

	cfg := types.DefaultSettings()
	cfg.SaveDir = tmpDir
	cfg.Segments = 1

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	mgr, err := NewManager(ctx, store, cfg, noopEmitter{})
	if err != nil {
		t.Fatalf("new manager: %v", err)
	}
	defer mgr.Close()

	if _, err := mgr.AddDownloads([]types.Request{{URL: srv.URL + "/reconn.bin", Dir: tmpDir, Segments: 1}}); err != nil {
		t.Fatalf("add download failed: %v", err)
	}

	deadline := time.Now().Add(10 * time.Second)
	var dlID string
	for time.Now().Before(deadline) {
		var done bool
		for _, d := range mgr.ListDownloads() {
			if d.Name == "reconn.bin" {
				dlID = d.ID
				done = d.Status == types.StatusCompleted
			}
		}
		if done {
			break
		}
		time.Sleep(30 * time.Millisecond)
	}

	chk, err := mgr.VerifyChecksum(dlID, "sha256", expectedHash)
	if err != nil || chk.Match == nil || !*chk.Match {
		t.Fatalf("expected clean SHA-256 after mid-stream reconnect, got %+v err=%v", chk, err)
	}

	// Verify Boost mode also recovers cleanly from a mid-stream drop without resetting progress.
	drops = 0
	if err := mgr.SetBoostSpeed(true); err != nil {
		t.Fatalf("SetBoostSpeed(true) failed: %v", err)
	}
	if _, err := mgr.AddDownloads([]types.Request{{URL: srv.URL + "/reconn-boost.bin", Dir: tmpDir}}); err != nil {
		t.Fatalf("add boost reconnect download failed: %v", err)
	}
	deadline2 := time.Now().Add(10 * time.Second)
	var boostID string
	for time.Now().Before(deadline2) {
		var done bool
		for _, d := range mgr.ListDownloads() {
			if d.Name == "reconn-boost.bin" {
				boostID = d.ID
				done = d.Status == types.StatusCompleted
			}
		}
		if done {
			break
		}
		time.Sleep(30 * time.Millisecond)
	}
	chk2, err := mgr.VerifyChecksum(boostID, "sha256", expectedHash)
	if err != nil || chk2.Match == nil || !*chk2.Match {
		t.Fatalf("expected clean SHA-256 after Boost mid-stream reconnect, got %+v err=%v", chk2, err)
	}
}

func TestRefreshTaskURL_MatchingAndMismatchedSize(t *testing.T) {
	payload := bytes.Repeat([]byte("REFRESH-OK-DATA-"), 8192) // 128 KiB
	sum := sha256.Sum256(payload)
	expectedHash := hex.EncodeToString(sum[:])

	expiredSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusForbidden)
	}))
	defer expiredSrv.Close()

	wrongSizeSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Accept-Ranges", "bytes")
		w.Header().Set("Content-Length", "1024")
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write(bytes.Repeat([]byte("X"), 1024))
	}))
	defer wrongSizeSrv.Close()

	validSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Accept-Ranges", "bytes")
		if r.Method == http.MethodHead {
			w.Header().Set("Content-Length", strconv.Itoa(len(payload)))
			w.WriteHeader(http.StatusOK)
			return
		}
		if rng := r.Header.Get("Range"); strings.HasPrefix(rng, "bytes=") {
			parts := strings.Split(strings.TrimPrefix(rng, "bytes="), "-")
			start, _ := strconv.ParseInt(parts[0], 10, 64)
			end := int64(len(payload) - 1)
			if parts[1] != "" {
				end, _ = strconv.ParseInt(parts[1], 10, 64)
			}
			if end >= int64(len(payload)) {
				end = int64(len(payload) - 1)
			}
			w.Header().Set("Content-Range", fmt.Sprintf("bytes %d-%d/%d", start, end, len(payload)))
			w.Header().Set("Content-Length", strconv.FormatInt(end-start+1, 10))
			w.WriteHeader(http.StatusPartialContent)
			_, _ = w.Write(payload[start : end+1])
			return
		}
		w.Header().Set("Content-Length", strconv.Itoa(len(payload)))
		_, _ = w.Write(payload)
	}))
	defer validSrv.Close()

	tmpDir := t.TempDir()
	store, err := storage.Open(":memory:")
	if err != nil {
		t.Fatalf("open store: %v", err)
	}
	defer store.Close()

	cfg := types.DefaultSettings()
	cfg.SaveDir = tmpDir
	cfg.Segments = 2

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	mgr, err := NewManager(ctx, store, cfg, noopEmitter{})
	if err != nil {
		t.Fatalf("new manager: %v", err)
	}
	defer mgr.Close()

	// Seed a partial .fgpart + expired task with known size.
	savePath := filepath.Join(tmpDir, "refresh.bin")
	tempPath := savePath + ".fgpart"
	half := len(payload) / 2
	partBuf := make([]byte, len(payload))
	copy(partBuf[:half], payload[:half])
	if err := os.WriteFile(tempPath, partBuf, 0o644); err != nil {
		t.Fatalf("write part: %v", err)
	}
	segs, pkts := BuildSegmentsAndPackets(1, int64(len(payload)))
	segs[0].Done = float64(half)
	SyncSegmentPackets(pkts, 0, int64(half), false)
	dl := &types.Download{
		ID:           "dl-refresh-1",
		Priority:     0,
		SegmentCount: 1,
		Name:         "refresh.bin",
		URL:          expiredSrv.URL + "/refresh.bin",
		Type:         types.TypeHTTP,
		Category:     "Other",
		Size:         int64(len(payload)),
		Downloaded:   int64(half),
		Status:       types.StatusExpired,
		Error:        "HTTP 403: link expired",
		SavePath:     savePath,
		TempPath:     tempPath,
		AddedAt:      time.Now().UnixMilli(),
		ScheduleMode: "none",
		Segments:     segs,
		Packets:      pkts,
	}
	if err := store.InsertDownload(dl); err != nil {
		t.Fatalf("insert download: %v", err)
	}
	mgr.mu.Lock()
	mgr.tasks = append(mgr.tasks, dl)
	mgr.mu.Unlock()

	// 1) Mismatched Content-Length must be rejected without modifying URL or .fgpart.
	if err := mgr.RefreshTaskURL(dl.ID, wrongSizeSrv.URL+"/refresh.bin"); err == nil {
		t.Fatalf("expected RefreshTaskURL to reject mismatched size")
	}
	if cur := mgr.ListDownloads()[0]; cur.URL != expiredSrv.URL+"/refresh.bin" || cur.Status != types.StatusExpired {
		t.Fatalf("expected URL and status unchanged after rejected refresh, got %+v", cur)
	}

	// 2) Matching Content-Length + Range support must succeed and complete the download.
	if err := mgr.RefreshTaskURL(dl.ID, validSrv.URL+"/refresh.bin"); err != nil {
		t.Fatalf("expected RefreshTaskURL to succeed, got %v", err)
	}

	deadline := time.Now().Add(10 * time.Second)
	for time.Now().Before(deadline) {
		d := mgr.ListDownloads()[0]
		if d.Status == types.StatusCompleted {
			break
		}
		time.Sleep(25 * time.Millisecond)
	}
	if d := mgr.ListDownloads()[0]; d.Status != types.StatusCompleted || d.URL != validSrv.URL+"/refresh.bin" {
		t.Fatalf("expected completed download with refreshed URL, got status=%s url=%s err=%s", d.Status, d.URL, d.Error)
	}
	chk, err := mgr.VerifyChecksum(dl.ID, "sha256", expectedHash)
	if err != nil || chk.Match == nil || !*chk.Match {
		t.Fatalf("expected clean SHA-256 after RefreshTaskURL, got %+v err=%v", chk, err)
	}
}

func TestMirrorFailover_HTTP(t *testing.T) {
	payload := bytes.Repeat([]byte("MIRROR-FAILOVER-"), 8192) // 128 KiB
	sum := sha256.Sum256(payload)
	expectedHash := hex.EncodeToString(sum[:])

	primarySrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusServiceUnavailable)
	}))
	defer primarySrv.Close()

	mirrorSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Accept-Ranges", "bytes")
		if r.Method == http.MethodHead {
			w.Header().Set("Content-Length", strconv.Itoa(len(payload)))
			w.WriteHeader(http.StatusOK)
			return
		}
		if rng := r.Header.Get("Range"); strings.HasPrefix(rng, "bytes=") {
			parts := strings.Split(strings.TrimPrefix(rng, "bytes="), "-")
			start, _ := strconv.ParseInt(parts[0], 10, 64)
			end := int64(len(payload) - 1)
			if parts[1] != "" {
				end, _ = strconv.ParseInt(parts[1], 10, 64)
			}
			if end >= int64(len(payload)) {
				end = int64(len(payload) - 1)
			}
			w.Header().Set("Content-Range", fmt.Sprintf("bytes %d-%d/%d", start, end, len(payload)))
			w.Header().Set("Content-Length", strconv.FormatInt(end-start+1, 10))
			w.WriteHeader(http.StatusPartialContent)
			_, _ = w.Write(payload[start : end+1])
			return
		}
		w.Header().Set("Content-Length", strconv.Itoa(len(payload)))
		_, _ = w.Write(payload)
	}))
	defer mirrorSrv.Close()

	tmpDir := t.TempDir()
	store, err := storage.Open(":memory:")
	if err != nil {
		t.Fatalf("open store: %v", err)
	}
	defer store.Close()

	cfg := types.DefaultSettings()
	cfg.SaveDir = tmpDir
	cfg.Segments = 2

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	mgr, err := NewManager(ctx, store, cfg, noopEmitter{})
	if err != nil {
		t.Fatalf("new manager: %v", err)
	}
	defer mgr.Close()

	if _, err := mgr.AddDownloads([]types.Request{{
		URL:        primarySrv.URL + "/mirror.bin",
		MirrorURLs: []string{mirrorSrv.URL + "/mirror.bin"},
		Dir:        tmpDir,
		Segments:   2,
	}}); err != nil {
		t.Fatalf("add download failed: %v", err)
	}

	deadline := time.Now().Add(10 * time.Second)
	var dl types.Download
	for time.Now().Before(deadline) {
		list := mgr.ListDownloads()
		if len(list) > 0 {
			dl = list[0]
			if dl.Status == types.StatusCompleted {
				break
			}
		}
		time.Sleep(25 * time.Millisecond)
	}
	if dl.Status != types.StatusCompleted {
		t.Fatalf("expected mirror failover download to complete, got status=%s err=%s", dl.Status, dl.Error)
	}
	if dl.ActiveMirror != mirrorSrv.URL+"/mirror.bin" {
		t.Fatalf("expected ActiveMirror=%q, got %q", mirrorSrv.URL+"/mirror.bin", dl.ActiveMirror)
	}
	chk, err := mgr.VerifyChecksum(dl.ID, "sha256", expectedHash)
	if err != nil || chk.Match == nil || !*chk.Match {
		t.Fatalf("expected clean SHA-256 after mirror failover, got %+v err=%v", chk, err)
	}
}

func TestRefreshLink_AuthContextAndETagChange(t *testing.T) {
	payloadV2 := bytes.Repeat([]byte("REFRESH-V2-AUTH-"), 4096) // 64 KiB
	sum := sha256.Sum256(payloadV2)
	expectedHash := hex.EncodeToString(sum[:])

	authHeaderSeen := false
	cookieSeen := false
	newSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") != "Bearer tok-xyz" || !strings.Contains(r.Header.Get("Cookie"), "sid=abc") {
			w.WriteHeader(http.StatusUnauthorized)
			return
		}
		authHeaderSeen = true
		cookieSeen = true
		w.Header().Set("Accept-Ranges", "bytes")
		w.Header().Set("ETag", `"etag-v2"`)
		if r.Method == http.MethodHead {
			w.Header().Set("Content-Length", strconv.Itoa(len(payloadV2)))
			w.WriteHeader(http.StatusOK)
			return
		}
		if rng := r.Header.Get("Range"); strings.HasPrefix(rng, "bytes=") {
			parts := strings.Split(strings.TrimPrefix(rng, "bytes="), "-")
			start, _ := strconv.ParseInt(parts[0], 10, 64)
			end := int64(len(payloadV2) - 1)
			if parts[1] != "" {
				end, _ = strconv.ParseInt(parts[1], 10, 64)
			}
			if end >= int64(len(payloadV2)) {
				end = int64(len(payloadV2) - 1)
			}
			w.Header().Set("Content-Range", fmt.Sprintf("bytes %d-%d/%d", start, end, len(payloadV2)))
			w.Header().Set("Content-Length", strconv.FormatInt(end-start+1, 10))
			w.WriteHeader(http.StatusPartialContent)
			_, _ = w.Write(payloadV2[start : end+1])
			return
		}
		w.Header().Set("Content-Length", strconv.Itoa(len(payloadV2)))
		_, _ = w.Write(payloadV2)
	}))
	defer newSrv.Close()

	tmpDir := t.TempDir()
	store, err := storage.Open(":memory:")
	if err != nil {
		t.Fatalf("open store: %v", err)
	}
	defer store.Close()

	cfg := types.DefaultSettings()
	cfg.SaveDir = tmpDir
	cfg.Segments = 1

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	mgr, err := NewManager(ctx, store, cfg, noopEmitter{})
	if err != nil {
		t.Fatalf("new manager: %v", err)
	}
	defer mgr.Close()

	// Seed an expired task with stale ETag "etag-v1" and stale .fgpart bytes, preserving auth headers/cookies.
	savePath := filepath.Join(tmpDir, "auth-etag.bin")
	tempPath := savePath + ".fgpart"
	stalePart := bytes.Repeat([]byte("STALE-"), 5461)
	if err := os.WriteFile(tempPath, stalePart, 0o644); err != nil {
		t.Fatalf("write stale part: %v", err)
	}
	segs, pkts := BuildSegmentsAndPackets(1, int64(len(payloadV2)))
	segs[0].Done = float64(len(stalePart))
	SyncSegmentPackets(pkts, 0, int64(len(stalePart)), false)
	dl := &types.Download{
		ID:           "dl-auth-etag",
		Priority:     0,
		SegmentCount: 1,
		Name:         "auth-etag.bin",
		URL:          "https://expired.invalid/auth-etag.bin",
		Type:         types.TypeHTTP,
		Category:     "Other",
		Size:         int64(len(payloadV2)),
		Downloaded:   int64(len(stalePart)),
		Status:       types.StatusExpired,
		Error:        "HTTP 410: link expired",
		SavePath:     savePath,
		TempPath:     tempPath,
		HeadersRaw:   "Authorization: Bearer tok-xyz",
		Cookies:      "sid=abc",
		ETag:         `"etag-v1"`,
		AddedAt:      time.Now().UnixMilli(),
		ScheduleMode: "none",
		Segments:     segs,
		Packets:      pkts,
	}
	if err := store.InsertDownload(dl); err != nil {
		t.Fatalf("insert download: %v", err)
	}
	mgr.mu.Lock()
	mgr.tasks = append(mgr.tasks, dl)
	mgr.mu.Unlock()

	if err := mgr.RefreshLink(dl.ID, newSrv.URL+"/auth-etag.bin"); err != nil {
		t.Fatalf("RefreshLink failed: %v", err)
	}

	deadline := time.Now().Add(10 * time.Second)
	for time.Now().Before(deadline) {
		if mgr.ListDownloads()[0].Status == types.StatusCompleted {
			break
		}
		time.Sleep(25 * time.Millisecond)
	}
	if !authHeaderSeen || !cookieSeen {
		t.Fatalf("expected Authorization header and Cookie to be preserved across RefreshLink")
	}
	chk, err := mgr.VerifyChecksum(dl.ID, "sha256", expectedHash)
	if err != nil || chk.Match == nil || !*chk.Match {
		t.Fatalf("expected clean SHA-256 after ETag change & refresh, got %+v err=%v", chk, err)
	}
}

func TestCrashRecovery_PartialFGPartAndSafeReopen(t *testing.T) {
	payload := bytes.Repeat([]byte("CRASH-RECOVER-"), 8192) // 112 KiB
	sum := sha256.Sum256(payload)
	expectedHash := hex.EncodeToString(sum[:])

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Accept-Ranges", "bytes")
		if r.Method == http.MethodHead {
			w.Header().Set("Content-Length", strconv.Itoa(len(payload)))
			w.WriteHeader(http.StatusOK)
			return
		}
		if rng := r.Header.Get("Range"); strings.HasPrefix(rng, "bytes=") {
			parts := strings.Split(strings.TrimPrefix(rng, "bytes="), "-")
			start, _ := strconv.ParseInt(parts[0], 10, 64)
			end := int64(len(payload) - 1)
			if parts[1] != "" {
				end, _ = strconv.ParseInt(parts[1], 10, 64)
			}
			if end >= int64(len(payload)) {
				end = int64(len(payload) - 1)
			}
			w.Header().Set("Content-Range", fmt.Sprintf("bytes %d-%d/%d", start, end, len(payload)))
			w.Header().Set("Content-Length", strconv.FormatInt(end-start+1, 10))
			w.WriteHeader(http.StatusPartialContent)
			_, _ = w.Write(payload[start : end+1])
			return
		}
		w.Header().Set("Content-Length", strconv.Itoa(len(payload)))
		_, _ = w.Write(payload)
	}))
	defer srv.Close()

	tmpDir := t.TempDir()
	dbPath := filepath.Join(tmpDir, "crash.db")
	store1, err := storage.Open(dbPath)
	if err != nil {
		t.Fatalf("open store1: %v", err)
	}

	// Simulate an interrupted download whose DB progress is ahead of the truncated .fgpart on disk.
	savePath := filepath.Join(tmpDir, "recover.bin")
	tempPath := savePath + ".fgpart"
	diskBytes := 16384
	if err := os.WriteFile(tempPath, payload[:diskBytes], 0o644); err != nil {
		t.Fatalf("write partial fgpart: %v", err)
	}
	segs, pkts := BuildSegmentsAndPackets(1, int64(len(payload)))
	segs[0].Done = float64(diskBytes * 2) // DB recorded more than disk actually has
	SyncSegmentPackets(pkts, 0, int64(diskBytes*2), true)
	dl := &types.Download{
		ID:           "dl-crash-1",
		Priority:     0,
		SegmentCount: 1,
		Name:         "recover.bin",
		URL:          srv.URL + "/recover.bin",
		Type:         types.TypeHTTP,
		Category:     "Other",
		Size:         int64(len(payload)),
		Downloaded:   int64(diskBytes * 2),
		Status:       types.StatusDownloading,
		SavePath:     savePath,
		TempPath:     tempPath,
		AddedAt:      time.Now().UnixMilli(),
		ScheduleMode: "none",
		Segments:     segs,
		Packets:      pkts,
	}
	if err := store1.InsertDownload(dl); err != nil {
		t.Fatalf("insert crash task: %v", err)
	}
	_ = store1.Close()

	// Reopen DB and Manager: task must transition cleanly to paused (no auto-start) and packets to pending.
	store2, err := storage.Open(dbPath)
	if err != nil {
		t.Fatalf("reopen store2: %v", err)
	}
	defer store2.Close()

	cfg := types.DefaultSettings()
	cfg.SaveDir = tmpDir
	cfg.Segments = 1

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	mgr, err := NewManager(ctx, store2, cfg, noopEmitter{})
	if err != nil {
		t.Fatalf("reopen manager: %v", err)
	}
	defer mgr.Close()

	got := mgr.ListDownloads()
	if len(got) != 1 || got[0].Status != types.StatusPaused {
		t.Fatalf("expected recovered task in paused state on reopen, got %+v", got)
	}
	for _, p := range got[0].Packets {
		if p.State == types.PacketActive {
			t.Fatalf("expected active packet reset to pending on crash recovery")
		}
	}

	// Resume must reconcile .fgpart disk bounds and complete with exact SHA-256.
	if err := mgr.ResumeDownload(dl.ID); err != nil {
		t.Fatalf("ResumeDownload failed: %v", err)
	}
	deadline := time.Now().Add(10 * time.Second)
	for time.Now().Before(deadline) {
		if mgr.ListDownloads()[0].Status == types.StatusCompleted {
			break
		}
		time.Sleep(25 * time.Millisecond)
	}
	chk, err := mgr.VerifyChecksum(dl.ID, "sha256", expectedHash)
	if err != nil || chk.Match == nil || !*chk.Match {
		t.Fatalf("expected clean SHA-256 after crash recovery & resume, got %+v err=%v", chk, err)
	}
}

func TestMagnetDirectAddWithoutPriorInspect(t *testing.T) {
	tmpDir := t.TempDir()
	store, err := storage.Open(":memory:")
	if err != nil {
		t.Fatalf("open store: %v", err)
	}
	defer store.Close()

	cfg := types.DefaultSettings()
	cfg.SaveDir = tmpDir
	cfg.DHT = false
	cfg.PEX = false

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	mgr, err := NewManager(ctx, store, cfg, noopEmitter{})
	if err != nil {
		t.Fatalf("new manager: %v", err)
	}
	defer mgr.Close()

	magnets := []types.Request{
		{URL: "magnet:?xt=urn:btih:0123456789abcdef0123456789abcdef01234567&dn=Ubuntu-ISO", Dir: tmpDir},
		{URL: "magnet:?xt=urn:btih:abcdef0123456789abcdef0123456789abcdef01&dn=Fedora-ISO", Dir: tmpDir},
	}
	res, err := mgr.AddDownloads(magnets)
	if err != nil {
		t.Fatalf("AddDownloads failed for magnet links without prior inspect: %v", err)
	}
	if res.Added != 2 {
		t.Fatalf("expected 2 magnets added, got %+v", res)
	}
	list := mgr.ListDownloads()
	if len(list) != 2 {
		t.Fatalf("expected 2 tasks, got %d", len(list))
	}
	for _, d := range list {
		if d.Type != types.TypeMagnet {
			t.Fatalf("expected TypeMagnet, got %s", d.Type)
		}
		if d.Status != types.StatusDownloading && d.Status != types.StatusQueued {
			t.Fatalf("expected magnet task downloading or queued, got %s", d.Status)
		}
	}
}

func TestHTTP403RangeFallbackAndReLink(t *testing.T) {
	payload := bytes.Repeat([]byte("Argon403FallbackTestPayload!"), 1024)
	sum := sha256.Sum256(payload)
	expectedHash := hex.EncodeToString(sum[:])

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/range403.bin":
			// Reject HEAD and Range GETs with 403, allow plain single-connection GET.
			if r.Method == http.MethodHead || r.Header.Get("Range") != "" {
				http.Error(w, "range forbidden", http.StatusForbidden)
				return
			}
			w.Header().Set("Content-Length", strconv.Itoa(len(payload)))
			w.WriteHeader(http.StatusOK)
			_, _ = w.Write(payload)
		case "/hotlink.bin":
			if r.Header.Get("Referer") != "https://trusted.example/" {
				http.Error(w, "hotlink forbidden", http.StatusForbidden)
				return
			}
			w.Header().Set("Content-Length", strconv.Itoa(len(payload)))
			w.Header().Set("Accept-Ranges", "bytes")
			w.WriteHeader(http.StatusOK)
			if r.Method != http.MethodHead {
				_, _ = w.Write(payload)
			}
		default:
			http.NotFound(w, r)
		}
	}))
	defer srv.Close()

	store, err := storage.Open(":memory:")
	if err != nil {
		t.Fatalf("open store: %v", err)
	}
	defer store.Close()

	tmpDir := t.TempDir()
	cfg := types.DefaultSettings()
	cfg.SaveDir = tmpDir
	cfg.Segments = 4

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	mgr, err := NewManager(ctx, store, cfg, noopEmitter{})
	if err != nil {
		t.Fatalf("new manager: %v", err)
	}
	defer mgr.Close()

	// 1. 403 on HEAD/Range falls back to single GET and completes cleanly.
	res, err := mgr.AddDownloads([]types.Request{{URL: srv.URL + "/range403.bin", Dir: tmpDir, Segments: 4}})
	if err != nil || res.Added != 1 {
		t.Fatalf("AddDownloads range403 failed: %+v err=%v", res, err)
	}

	// 2. Hotlink-protected URL initially fails with 403 forbidden message, then succeeds via ReLinkDownload with Referer.
	res2, err := mgr.AddDownloads([]types.Request{{URL: srv.URL + "/hotlink.bin", Dir: tmpDir, Segments: 1}})
	if err != nil || res2.Added != 1 {
		t.Fatalf("AddDownloads hotlink failed: %+v err=%v", res2, err)
	}

	var hotlinkID string
	deadline := time.Now().Add(8 * time.Second)
	for time.Now().Before(deadline) {
		list := mgr.ListDownloads()
		var rangeDone bool
		for _, d := range list {
			if d.Name == "range403.bin" && d.Status == types.StatusCompleted {
				rangeDone = true
			}
			if d.Name == "hotlink.bin" && d.Status == types.StatusExpired {
				hotlinkID = d.ID
				if !strings.Contains(strings.ToLower(d.Error), "403") || !strings.Contains(strings.ToLower(d.Error), "forbidden") {
					t.Fatalf("expected 403 forbidden message, got %q", d.Error)
				}
			}
		}
		if rangeDone && hotlinkID != "" {
			break
		}
		time.Sleep(50 * time.Millisecond)
	}
	if hotlinkID == "" {
		t.Fatalf("timed out waiting for range403 completion and hotlink 403 failure: %+v", mgr.ListDownloads())
	}

	for _, d := range mgr.ListDownloads() {
		if d.Name == "range403.bin" {
			c, e := mgr.VerifyChecksum(d.ID, "sha256", expectedHash)
			if e != nil || c.Match == nil || !*c.Match {
				t.Fatalf("range403.bin checksum mismatch: %+v err=%v", c, e)
			}
		}
	}

	if err := mgr.ReLinkDownload(hotlinkID, "", "Referer: https://trusted.example/"); err != nil {
		t.Fatalf("ReLinkDownload with Referer failed: %v", err)
	}

	deadline2 := time.Now().Add(8 * time.Second)
	for time.Now().Before(deadline2) {
		for _, d := range mgr.ListDownloads() {
			if d.ID == hotlinkID && d.Status == types.StatusCompleted {
				c, e := mgr.VerifyChecksum(hotlinkID, "sha256", expectedHash)
				if e != nil || c.Match == nil || !*c.Match {
					t.Fatalf("hotlink.bin checksum mismatch: %+v err=%v", c, e)
				}
				return
			}
		}
		time.Sleep(50 * time.Millisecond)
	}
	t.Fatalf("timed out waiting for hotlink.bin to complete after ReLinkDownload")
}
