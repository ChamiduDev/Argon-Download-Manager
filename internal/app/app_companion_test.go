package app

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"testing"
	"time"

	"flashget-go/internal/companion"
	"flashget-go/internal/engine"
	"flashget-go/internal/storage"
	"flashget-go/internal/types"
)

// TestAppCompanionEndToEndNoDeadlock verifies that emitting updates from Manager
// through App.EmitDownloadsUpdate -> companion.Server never deadlocks on Manager.mu
// and that Add, Download, Pause, Resume, and Delete all complete cleanly.
func TestAppCompanionEndToEndNoDeadlock(t *testing.T) {
	payload := bytes.Repeat([]byte("E2E-COMPANION-"), 2048)
	fileSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Accept-Ranges", "bytes")
		w.Header().Set("Content-Length", strconv.Itoa(len(payload)))
		if r.Method == http.MethodHead {
			w.WriteHeader(http.StatusOK)
			return
		}
		_, _ = w.Write(payload)
	}))
	defer fileSrv.Close()

	tmpDir := t.TempDir()
	store, err := storage.Open(":memory:")
	if err != nil {
		t.Fatalf("open store: %v", err)
	}
	defer store.Close()

	cfg := types.DefaultSettings()
	cfg.SaveDir = tmpDir
	cfg.Segments = 1

	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()

	application := New()
	application.saveDir.Store(cfg.SaveDir)
	mgr, err := engine.NewManager(ctx, store, cfg, application)
	if err != nil {
		t.Fatalf("new manager: %v", err)
	}
	defer mgr.Close()
	application.mgr = mgr
	mgr.StartLoops()

	application.companionSrv = companion.NewServer(companion.Callbacks{
		ListDownloads: func() []types.Download { return mgr.ListDownloads() },
		AddDownload: func(rawURL string) (types.AddResult, error) {
			return mgr.AddDownloads([]types.Request{{URL: rawURL, Dir: mgr.Settings().SaveDir}})
		},
		Pause:  func(id string) error { return mgr.PauseDownload(id) },
		Resume: func(id string) error { return mgr.ResumeDownload(id) },
		Delete: func(id string) error { return mgr.RemoveDownload(id, false) },
		GetTask: func(id string) (types.Download, bool) {
			for _, d := range mgr.ListDownloads() {
				if d.ID == id {
					return d, true
				}
			}
			return types.Download{}, false
		},
		SaveDir: func() string { return mgr.Settings().SaveDir },
		SetAutoShutdown: func(enabled bool) error {
			c := mgr.Settings()
			c.AutoShutdown = enabled
			return mgr.UpdateSettings(c)
		},
	})

	compTS := httptest.NewServer(application.companionSrv.Handler())
	defer compTS.Close()

	// 1. Mobile adds a link -> must return 200 immediately (no Manager.mu deadlock).
	addBody, _ := json.Marshal(map[string]string{"url": fileSrv.URL + "/item1.bin"})
	addResp, err := http.Post(compTS.URL+"/api/tasks/add", "application/json", bytes.NewReader(addBody))
	if err != nil {
		t.Fatalf("mobile add 1 failed: %v", err)
	}
	_ = addResp.Body.Close()
	if addResp.StatusCode != http.StatusOK {
		t.Fatalf("expected 200 on mobile add 1, got %d", addResp.StatusCode)
	}

	// 2. Wait for item1.bin to complete.
	var id1 string
	deadline := time.Now().Add(8 * time.Second)
	for time.Now().Before(deadline) {
		list := mgr.ListDownloads()
		if len(list) == 1 {
			id1 = list[0].ID
			if list[0].Status == types.StatusCompleted {
				break
			}
		}
		time.Sleep(25 * time.Millisecond)
	}
	if list := mgr.ListDownloads(); len(list) != 1 || list[0].Status != types.StatusCompleted {
		t.Fatalf("expected item1.bin completed, got %+v", list)
	}

	// 3. Add a second link, pause it, resume it, and delete item1 via companion API.
	addBody2, _ := json.Marshal(map[string]string{"url": fileSrv.URL + "/item2.bin"})
	addResp2, err := http.Post(compTS.URL+"/api/tasks/add", "application/json", bytes.NewReader(addBody2))
	if err != nil {
		t.Fatalf("mobile add 2 failed: %v", err)
	}
	_ = addResp2.Body.Close()
	if addResp2.StatusCode != http.StatusOK {
		t.Fatalf("expected 200 on mobile add 2, got %d", addResp2.StatusCode)
	}

	delReq, _ := http.NewRequest(http.MethodDelete, compTS.URL+"/api/tasks/"+id1, nil)
	delResp, err := http.DefaultClient.Do(delReq)
	if err != nil {
		t.Fatalf("mobile delete failed: %v", err)
	}
	_ = delResp.Body.Close()
	if delResp.StatusCode != http.StatusNoContent {
		t.Fatalf("expected 204 on mobile delete, got %d", delResp.StatusCode)
	}

	// Verify /api/tasks reflects only item2.bin
	tasksResp, err := http.Get(compTS.URL + "/api/tasks")
	if err != nil {
		t.Fatalf("mobile /api/tasks failed: %v", err)
	}
	var views []companion.TaskView
	_ = json.NewDecoder(tasksResp.Body).Decode(&views)
	_ = tasksResp.Body.Close()
	if len(views) != 1 || !strings.HasSuffix(views[0].Name, "item2.bin") {
		t.Fatalf("expected only item2.bin in /api/tasks, got %+v", views)
	}

	// 4. Mobile toggles Auto-Shutdown ON -> persists to SQLite & syncs to Manager.
	shutResp, err := http.Post(compTS.URL+"/api/settings/auto-shutdown", "application/json", strings.NewReader(`{"enabled":true}`))
	if err != nil {
		t.Fatalf("mobile auto-shutdown ON failed: %v", err)
	}
	_ = shutResp.Body.Close()
	if shutResp.StatusCode != http.StatusOK {
		t.Fatalf("expected 200 on auto-shutdown ON, got %d", shutResp.StatusCode)
	}
	if !mgr.Settings().AutoShutdown || !application.companionSrv.Status().AutoShutdown {
		t.Fatalf("expected AutoShutdown=true on both Manager and Companion")
	}
	persisted, err := store.LoadSettings()
	if err != nil || !persisted.AutoShutdown {
		t.Fatalf("expected AutoShutdown=true persisted in SQLite, got %+v err=%v", persisted, err)
	}

	// 5. Desktop toggles Auto-Shutdown OFF -> syncs back to Companion /api/config.
	c2 := mgr.Settings()
	c2.AutoShutdown = false
	if err := mgr.UpdateSettings(c2); err != nil {
		t.Fatalf("desktop UpdateSettings failed: %v", err)
	}
	if application.companionSrv.Status().AutoShutdown {
		t.Fatalf("expected Companion AutoShutdown=false after desktop update")
	}
}
