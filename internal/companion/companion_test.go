package companion

import (
	"bytes"
	"encoding/json"
	"io"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"flashget-go/internal/types"
)

func TestCompanionOptionalPINAndAuthGate(t *testing.T) {
	srv := NewServer(Callbacks{
		ListDownloads: func() []types.Download { return []types.Download{} },
	})
	ts := httptest.NewServer(srv.Handler())
	defer ts.Close()

	// 1. Default pinRequired=false allows LAN access without PIN cookie.
	if srv.Status().PinRequired {
		t.Fatalf("expected PinRequired=false by default")
	}
	openResp, err := http.Get(ts.URL + "/api/tasks")
	if err != nil {
		t.Fatalf("open /api/tasks: %v", err)
	}
	_ = openResp.Body.Close()
	if openResp.StatusCode != http.StatusOK {
		t.Fatalf("expected 200 when pinRequired=false, got %d", openResp.StatusCode)
	}

	// 2. Enable pinRequired=true -> unauthenticated /api/tasks must return 401.
	st := srv.SetPinRequired(true)
	if !st.PinRequired || len(st.PIN) != 6 {
		t.Fatalf("expected PinRequired=true with 6-digit PIN, got %+v", st)
	}
	resp, err := http.Get(ts.URL + "/api/tasks")
	if err != nil {
		t.Fatalf("get tasks: %v", err)
	}
	_ = resp.Body.Close()
	if resp.StatusCode != http.StatusUnauthorized {
		t.Fatalf("expected 401 when pinRequired=true without cookie, got %d", resp.StatusCode)
	}

	// 3. Wrong PIN triggers 401 and rate-limits after maxLoginFailures.
	for i := 0; i < maxLoginFailures; i++ {
		r, err := http.Post(ts.URL+"/api/auth/login", "application/json", strings.NewReader(`{"pin":"000000"}`))
		if err != nil {
			t.Fatalf("login attempt %d: %v", i, err)
		}
		_ = r.Body.Close()
	}
	rLim, err := http.Post(ts.URL+"/api/auth/login", "application/json", strings.NewReader(`{"pin":"`+st.PIN+`"}`))
	if err != nil {
		t.Fatalf("rate-limited login: %v", err)
	}
	_ = rLim.Body.Close()
	if rLim.StatusCode != http.StatusTooManyRequests {
		t.Fatalf("expected 429 after %d failures, got %d", maxLoginFailures, rLim.StatusCode)
	}

	// Reset attempts and log in with valid PIN.
	srv.mu.Lock()
	srv.attempts = make(map[string]loginAttempt)
	srv.mu.Unlock()

	loginResp, err := http.Post(ts.URL+"/api/auth/login", "application/json", strings.NewReader(`{"pin":"`+st.PIN+`"}`))
	if err != nil {
		t.Fatalf("valid login failed: %v", err)
	}
	_ = loginResp.Body.Close()
	if loginResp.StatusCode != http.StatusOK {
		t.Fatalf("expected 200 for valid PIN, got %d", loginResp.StatusCode)
	}
	var sessionCookie *http.Cookie
	for _, c := range loginResp.Cookies() {
		if c.Name == sessionCookieName {
			sessionCookie = c
		}
	}
	if sessionCookie == nil || !sessionCookie.HttpOnly {
		t.Fatalf("expected HttpOnly %s cookie, got %+v", sessionCookieName, sessionCookie)
	}

	req, _ := http.NewRequest(http.MethodGet, ts.URL+"/api/tasks", nil)
	req.AddCookie(sessionCookie)
	authResp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatalf("authenticated /api/tasks failed: %v", err)
	}
	_ = authResp.Body.Close()
	if authResp.StatusCode != http.StatusOK {
		t.Fatalf("expected 200 with session cookie, got %d", authResp.StatusCode)
	}

	// 4. Rotating PIN invalidates existing sessions.
	srv.RotatePIN()
	req2, _ := http.NewRequest(http.MethodGet, ts.URL+"/api/tasks", nil)
	req2.AddCookie(sessionCookie)
	afterRotate, err := http.DefaultClient.Do(req2)
	if err != nil {
		t.Fatalf("post-rotate request failed: %v", err)
	}
	_ = afterRotate.Body.Close()
	if afterRotate.StatusCode != http.StatusUnauthorized {
		t.Fatalf("expected 401 after PIN rotation, got %d", afterRotate.StatusCode)
	}
}

func TestCompanionTwoWayTransferUploadAndSharedPull(t *testing.T) {
	saveRoot := t.TempDir()
	sharedDir := t.TempDir()
	sharedPayload := []byte("SHARED-DESKTOP-FILE-CONTENT-12345")
	sharedPath := filepath.Join(sharedDir, "notes.txt")
	if err := os.WriteFile(sharedPath, sharedPayload, 0o644); err != nil {
		t.Fatalf("write shared file: %v", err)
	}

	srv := NewServer(Callbacks{
		ListDownloads: func() []types.Download { return []types.Download{} },
		SaveDir:       func() string { return saveRoot },
	})
	srv.SetTheme("light", "#ff5500")
	ts := httptest.NewServer(srv.Handler())
	defer ts.Close()

	// 1. Verify /api/config reflects theme, accentColor, and pinRequired.
	cfgResp, err := http.Get(ts.URL + "/api/config")
	if err != nil {
		t.Fatalf("get /api/config: %v", err)
	}
	var cfgMap map[string]any
	_ = json.NewDecoder(cfgResp.Body).Decode(&cfgMap)
	_ = cfgResp.Body.Close()
	if cfgMap["theme"] != "light" || cfgMap["accentColor"] != "#ff5500" || cfgMap["pinRequired"] != false {
		t.Fatalf("unexpected /api/config: %+v", cfgMap)
	}

	// 2. Phone -> Desktop upload with traversal filename must sanitize into CompanionUploads/.
	var bodyBuf bytes.Buffer
	mw := multipart.NewWriter(&bodyBuf)
	fw, err := mw.CreateFormFile("file", "../../evil-name.txt")
	if err != nil {
		t.Fatalf("CreateFormFile: %v", err)
	}
	_, _ = fw.Write([]byte("PHONE-UPLOAD-DATA"))
	_ = mw.Close()

	upReq, _ := http.NewRequest(http.MethodPost, ts.URL+"/api/files/upload", &bodyBuf)
	upReq.Header.Set("Content-Type", mw.FormDataContentType())
	upResp, err := http.DefaultClient.Do(upReq)
	if err != nil {
		t.Fatalf("upload failed: %v", err)
	}
	var upOut map[string]any
	_ = json.NewDecoder(upResp.Body).Decode(&upOut)
	_ = upResp.Body.Close()
	if upResp.StatusCode != http.StatusOK || upOut["name"] != "evil-name.txt" {
		t.Fatalf("unexpected upload response (%d): %+v", upResp.StatusCode, upOut)
	}
	uploadedPath := filepath.Join(saveRoot, "CompanionUploads", "evil-name.txt")
	if got, err := os.ReadFile(uploadedPath); err != nil || string(got) != "PHONE-UPLOAD-DATA" {
		t.Fatalf("expected uploaded file at %s, err=%v", uploadedPath, err)
	}

	// 3. Desktop -> Phone ShareFile + GET /api/shared + Range pull.
	list, err := srv.ShareFile(sharedPath)
	if err != nil || len(list) != 1 {
		t.Fatalf("ShareFile failed: list=%+v err=%v", list, err)
	}
	rngReq, _ := http.NewRequest(http.MethodGet, ts.URL+"/api/shared/"+list[0].ID+"/pull", nil)
	rngReq.Header.Set("Range", "bytes=0-5")
	rngResp, err := http.DefaultClient.Do(rngReq)
	if err != nil {
		t.Fatalf("shared range pull failed: %v", err)
	}
	slice, _ := io.ReadAll(rngResp.Body)
	_ = rngResp.Body.Close()
	if rngResp.StatusCode != http.StatusPartialContent || string(slice) != "SHARED" {
		t.Fatalf("expected 206 with 'SHARED', got %d %q", rngResp.StatusCode, string(slice))
	}
}

func TestCompanionPullRangeAndTraversalRejection(t *testing.T) {
	saveRoot := t.TempDir()
	outsideDir := t.TempDir()

	goodFile := filepath.Join(saveRoot, "sample.bin")
	payload := []byte("0123456789ABCDEFGHIJKLMNOPQRSTUVWXYZ")
	if err := os.WriteFile(goodFile, payload, 0o644); err != nil {
		t.Fatalf("write good file: %v", err)
	}
	outsideFile := filepath.Join(outsideDir, "secret.txt")
	if err := os.WriteFile(outsideFile, []byte("SECRET"), 0o644); err != nil {
		t.Fatalf("write outside file: %v", err)
	}
	dirTask := filepath.Join(saveRoot, "torrent-folder")
	if err := os.MkdirAll(dirTask, 0o755); err != nil {
		t.Fatalf("mkdir torrent-folder: %v", err)
	}

	tasks := map[string]types.Download{
		"good": {
			ID:       "good",
			Name:     "sample.bin",
			Status:   types.StatusCompleted,
			SavePath: goodFile,
			Size:     int64(len(payload)),
		},
		"escape": {
			ID:       "escape",
			Name:     "secret.txt",
			Status:   types.StatusCompleted,
			SavePath: filepath.Join(saveRoot, "..", filepath.Base(outsideDir), "secret.txt"),
		},
		"folder": {
			ID:       "folder",
			Name:     "torrent-folder",
			Status:   types.StatusCompleted,
			SavePath: dirTask,
		},
	}

	srv := NewServer(Callbacks{
		ListDownloads: func() []types.Download {
			return []types.Download{tasks["good"], tasks["escape"], tasks["folder"]}
		},
		GetTask: func(id string) (types.Download, bool) {
			d, ok := tasks[id]
			return d, ok
		},
		SaveDir: func() string { return saveRoot },
	})
	ts := httptest.NewServer(srv.Handler())
	defer ts.Close()

	// Check canPull flags in /api/tasks
	listResp, err := http.Get(ts.URL + "/api/tasks")
	if err != nil {
		t.Fatalf("list tasks: %v", err)
	}
	var views []TaskView
	_ = json.NewDecoder(listResp.Body).Decode(&views)
	_ = listResp.Body.Close()
	if len(views) != 3 || !views[0].CanPull || views[1].CanPull || views[2].CanPull {
		t.Fatalf("unexpected CanPull flags: %+v", views)
	}

	// 1. Path traversal / outside file must be rejected with 403.
	escResp, err := http.Get(ts.URL + "/api/tasks/escape/pull")
	if err != nil {
		t.Fatalf("escape pull: %v", err)
	}
	_ = escResp.Body.Close()
	if escResp.StatusCode != http.StatusForbidden {
		t.Fatalf("expected 403 for path traversal pull, got %d", escResp.StatusCode)
	}

	// 2. Folder task pull must fail cleanly with 400.
	dirResp, err := http.Get(ts.URL + "/api/tasks/folder/pull")
	if err != nil {
		t.Fatalf("folder pull: %v", err)
	}
	_ = dirResp.Body.Close()
	if dirResp.StatusCode != http.StatusBadRequest {
		t.Fatalf("expected 400 for directory pull, got %d", dirResp.StatusCode)
	}

	// 3. Valid Range request must return 206 Partial Content with exact slice.
	rngReq, _ := http.NewRequest(http.MethodGet, ts.URL+"/api/tasks/good/pull", nil)
	rngReq.Header.Set("Range", "bytes=0-9")
	rngResp, err := http.DefaultClient.Do(rngReq)
	if err != nil {
		t.Fatalf("range pull: %v", err)
	}
	body, _ := io.ReadAll(rngResp.Body)
	_ = rngResp.Body.Close()
	if rngResp.StatusCode != http.StatusPartialContent {
		t.Fatalf("expected 206 Partial Content, got %d", rngResp.StatusCode)
	}
	if !bytes.Equal(body, payload[:10]) {
		t.Fatalf("expected range body %q, got %q", payload[:10], body)
	}

	// 4. QR SVG generator produces valid SVG.
	svg, err := srv.QRSVG()
	if err != nil || !strings.HasPrefix(svg, "<svg ") || !strings.Contains(svg, "<path ") {
		t.Fatalf("expected valid QR SVG, got err=%v len=%d", err, len(svg))
	}
}
