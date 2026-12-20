package companion

import (
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"time"

	"flashget-go/internal/system"
	"flashget-go/internal/types"
)

func (s *Server) Handler() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("/", s.handleIndex)
	mux.HandleFunc("/api/config", s.handleConfig)
	mux.HandleFunc("/api/auth/login", s.handleLogin)
	mux.HandleFunc("/api/auth/logout", s.handleLogout)
	mux.HandleFunc("/api/tasks", s.requireAuth(s.handleListTasks))
	mux.HandleFunc("/api/tasks/add", s.requireAuth(s.handleAddTask))
	mux.HandleFunc("/api/tasks/", s.requireAuth(s.handleTaskAction))
	mux.HandleFunc("/api/files/upload", s.requireAuth(s.handleUpload))
	mux.HandleFunc("/api/shared", s.requireAuth(s.handleListShared))
	mux.HandleFunc("/api/shared/", s.requireAuth(s.handleSharedPull))
	mux.HandleFunc("/api/settings/auto-shutdown", s.requireAuth(s.handleAutoShutdown))
	mux.HandleFunc("/api/events", s.requireAuth(s.handleEvents))
	return mux
}

func (s *Server) requireAuth(next http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if s.isPinRequired() && !s.isValidSession(r) {
			http.Error(w, "unauthorized", http.StatusUnauthorized)
			return
		}
		next(w, r)
	}
}

func (s *Server) handleIndex(w http.ResponseWriter, r *http.Request) {
	if r.URL.Path != "/" {
		http.NotFound(w, r)
		return
	}
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.Header().Set("Cache-Control", "no-store")
	_, _ = w.Write(mobileUIHTML)
}

func (s *Server) handleConfig(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	st := s.Status()
	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("Cache-Control", "no-store")
	_ = json.NewEncoder(w).Encode(map[string]any{
		"pinRequired":  st.PinRequired,
		"theme":        st.Theme,
		"accentColor":  st.AccentColor,
		"autoShutdown": st.AutoShutdown,
	})
}

func (s *Server) handleLogin(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	r.Body = http.MaxBytesReader(w, r.Body, 4096)
	var body struct {
		PIN string `json:"pin"`
	}
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
		http.Error(w, "invalid request", http.StatusBadRequest)
		return
	}
	tok, limited, ok := s.verifyPINAndCreateSession(r.RemoteAddr, body.PIN)
	if limited {
		http.Error(w, "too many attempts, try again in a minute", http.StatusTooManyRequests)
		return
	}
	if !ok {
		http.Error(w, "invalid PIN", http.StatusUnauthorized)
		return
	}
	http.SetCookie(w, &http.Cookie{
		Name:     sessionCookieName,
		Value:    tok,
		Path:     "/",
		HttpOnly: true,
		SameSite: http.SameSiteLaxMode,
		MaxAge:   int(sessionTTL.Seconds()),
	})
	w.Header().Set("Content-Type", "application/json")
	_, _ = w.Write([]byte(`{"ok":true}`))
}

func (s *Server) handleLogout(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	s.deleteSession(r)
	http.SetCookie(w, &http.Cookie{
		Name:     sessionCookieName,
		Value:    "",
		Path:     "/",
		HttpOnly: true,
		SameSite: http.SameSiteLaxMode,
		MaxAge:   -1,
	})
	w.Header().Set("Content-Type", "application/json")
	_, _ = w.Write([]byte(`{"ok":true}`))
}

func (s *Server) BuildTaskViews() []TaskView {
	if s.cb.ListDownloads == nil {
		return []TaskView{}
	}
	saveRoot := ""
	if s.cb.SaveDir != nil {
		saveRoot = s.cb.SaveDir()
	}
	return s.BuildTaskViewsFrom(s.cb.ListDownloads(), saveRoot)
}

// BuildTaskViewsFrom converts an already-captured download slice without re-entering Manager locks.
func (s *Server) BuildTaskViewsFrom(list []types.Download, saveRoot string) []TaskView {
	out := make([]TaskView, 0, len(list))
	for _, d := range list {
		out = append(out, TaskView{
			ID:         d.ID,
			Name:       d.Name,
			Status:     d.Status,
			Size:       d.Size,
			Downloaded: d.Downloaded,
			Speed:      d.Speed,
			CanPull:    canPullTask(d, saveRoot),
		})
	}
	return out
}

func canPullTask(d types.Download, saveRoot string) bool {
	if d.Status != types.StatusCompleted {
		return false
	}
	safePath, err := ResolveSafeFile(saveRoot, d.SavePath)
	if err != nil {
		return false
	}
	info, err := os.Stat(safePath)
	return err == nil && !info.IsDir() && info.Mode().IsRegular()
}

// ResolveSafeFile validates targetPath against baseDir (blocking .. traversal and symlink escapes).
func ResolveSafeFile(baseDir, targetPath string) (string, error) {
	if strings.TrimSpace(targetPath) == "" {
		return "", fmt.Errorf("empty file path")
	}
	if strings.TrimSpace(baseDir) == "" {
		return "", fmt.Errorf("empty download root")
	}
	absBase, err := filepath.Abs(baseDir)
	if err != nil {
		return "", err
	}
	resolvedBase, err := filepath.EvalSymlinks(absBase)
	if err != nil {
		resolvedBase = absBase
	}

	absTarget, err := filepath.Abs(targetPath)
	if err != nil {
		return "", err
	}
	rel, err := filepath.Rel(absBase, absTarget)
	if err != nil || rel == ".." || strings.HasPrefix(rel, ".."+string(filepath.Separator)) || filepath.IsAbs(rel) {
		return "", fmt.Errorf("path escapes download directory")
	}

	resolvedTarget, err := filepath.EvalSymlinks(absTarget)
	if err != nil {
		return "", err
	}
	relResolved, err := filepath.Rel(resolvedBase, resolvedTarget)
	if err != nil || relResolved == ".." || strings.HasPrefix(relResolved, ".."+string(filepath.Separator)) || filepath.IsAbs(relResolved) {
		return "", fmt.Errorf("symlink escapes download directory")
	}
	return resolvedTarget, nil
}

func (s *Server) handleListTasks(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(s.BuildTaskViews())
}

func (s *Server) handleAddTask(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	r.Body = http.MaxBytesReader(w, r.Body, 16384)
	var body struct {
		URL string `json:"url"`
	}
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
		http.Error(w, "invalid JSON", http.StatusBadRequest)
		return
	}
	rawURL := strings.TrimSpace(body.URL)
	if err := system.ValidateURL(rawURL); err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}
	if s.cb.AddDownload == nil {
		http.Error(w, "unavailable", http.StatusServiceUnavailable)
		return
	}
	res, err := s.cb.AddDownload(rawURL)
	if err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(res)
}

func (s *Server) handleTaskAction(w http.ResponseWriter, r *http.Request) {
	rest := strings.TrimPrefix(r.URL.Path, "/api/tasks/")
	parts := strings.Split(strings.Trim(rest, "/"), "/")
	if len(parts) == 0 || parts[0] == "" {
		http.NotFound(w, r)
		return
	}
	id := parts[0]

	if len(parts) == 1 && r.Method == http.MethodDelete {
		if s.cb.Delete == nil {
			http.Error(w, "unavailable", http.StatusServiceUnavailable)
			return
		}
		if err := s.cb.Delete(id); err != nil {
			http.Error(w, err.Error(), http.StatusBadRequest)
			return
		}
		w.WriteHeader(http.StatusNoContent)
		return
	}

	if len(parts) != 2 {
		http.NotFound(w, r)
		return
	}
	action := parts[1]
	switch action {
	case "pause":
		if r.Method != http.MethodPost {
			http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
			return
		}
		if s.cb.Pause == nil {
			http.Error(w, "unavailable", http.StatusServiceUnavailable)
			return
		}
		if err := s.cb.Pause(id); err != nil {
			http.Error(w, err.Error(), http.StatusBadRequest)
			return
		}
		w.WriteHeader(http.StatusNoContent)
	case "resume":
		if r.Method != http.MethodPost {
			http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
			return
		}
		if s.cb.Resume == nil {
			http.Error(w, "unavailable", http.StatusServiceUnavailable)
			return
		}
		if err := s.cb.Resume(id); err != nil {
			http.Error(w, err.Error(), http.StatusBadRequest)
			return
		}
		w.WriteHeader(http.StatusNoContent)
	case "pull":
		if r.Method != http.MethodGet {
			http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
			return
		}
		s.handlePullFile(w, r, id)
	default:
		http.NotFound(w, r)
	}
}

func (s *Server) handlePullFile(w http.ResponseWriter, r *http.Request, id string) {
	if s.cb.GetTask == nil || s.cb.SaveDir == nil {
		http.Error(w, "unavailable", http.StatusServiceUnavailable)
		return
	}
	d, ok := s.cb.GetTask(id)
	if !ok {
		http.NotFound(w, r)
		return
	}
	if d.Status != types.StatusCompleted {
		http.Error(w, "download is not completed", http.StatusBadRequest)
		return
	}
	safePath, err := ResolveSafeFile(s.cb.SaveDir(), d.SavePath)
	if err != nil {
		http.Error(w, "forbidden file path", http.StatusForbidden)
		return
	}
	serveLocalFile(w, r, safePath)
}

func (s *Server) handleUpload(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	if s.cb.SaveDir == nil || strings.TrimSpace(s.cb.SaveDir()) == "" {
		http.Error(w, "download directory unavailable", http.StatusServiceUnavailable)
		return
	}
	saveRoot := s.cb.SaveDir()
	uploadDir := filepath.Join(saveRoot, "CompanionUploads")
	if err := os.MkdirAll(uploadDir, 0o755); err != nil {
		http.Error(w, "failed to create upload directory", http.StatusInternalServerError)
		return
	}

	r.Body = http.MaxBytesReader(w, r.Body, maxUploadBytes)
	if err := r.ParseMultipartForm(32 << 20); err != nil {
		http.Error(w, "invalid or oversized upload (max 512 MB)", http.StatusBadRequest)
		return
	}
	defer func() {
		if r.MultipartForm != nil {
			_ = r.MultipartForm.RemoveAll()
		}
	}()

	file, hdr, err := r.FormFile("file")
	if err != nil {
		http.Error(w, "missing file field", http.StatusBadRequest)
		return
	}
	defer file.Close()

	baseName := system.SanitizeFilename(hdr.Filename)
	uniqueName := system.UniqueName(baseName, func(cand string) bool {
		_, stErr := os.Stat(filepath.Join(uploadDir, cand))
		return stErr == nil
	})
	destPath, err := system.ResolveSafePath(saveRoot, "CompanionUploads", uniqueName)
	if err != nil {
		http.Error(w, "unsafe upload filename", http.StatusForbidden)
		return
	}

	out, err := os.OpenFile(destPath, os.O_CREATE|os.O_WRONLY|os.O_EXCL, 0o644)
	if err != nil {
		http.Error(w, "failed to write uploaded file", http.StatusInternalServerError)
		return
	}
	written, copyErr := io.Copy(out, file)
	closeErr := out.Close()
	if copyErr != nil || closeErr != nil {
		_ = os.Remove(destPath)
		http.Error(w, "upload failed during write", http.StatusInternalServerError)
		return
	}

	if data, err := json.Marshal(map[string]any{
		"name": filepath.Base(destPath),
		"size": written,
	}); err == nil {
		s.BroadcastEvent("file_uploaded", data)
	}
	if s.cb.OnUpload != nil {
		s.cb.OnUpload(filepath.Base(destPath), destPath)
	}

	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(map[string]any{
		"ok":   true,
		"name": filepath.Base(destPath),
		"size": written,
	})
}

func (s *Server) handleAutoShutdown(w http.ResponseWriter, r *http.Request) {
	if r.Method == http.MethodGet {
		st := s.Status()
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(map[string]bool{"autoShutdown": st.AutoShutdown})
		return
	}
	if r.Method != http.MethodPost {
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	r.Body = http.MaxBytesReader(w, r.Body, 4096)
	var body struct {
		Enabled bool `json:"enabled"`
	}
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
		http.Error(w, "invalid JSON", http.StatusBadRequest)
		return
	}
	if s.cb.SetAutoShutdown == nil {
		http.Error(w, "unavailable", http.StatusServiceUnavailable)
		return
	}
	if err := s.cb.SetAutoShutdown(body.Enabled); err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	st := s.Status()
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(map[string]bool{"autoShutdown": st.AutoShutdown})
}

func (s *Server) handleListShared(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(s.ListSharedFiles())
}

func (s *Server) handleSharedPull(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	rest := strings.TrimPrefix(r.URL.Path, "/api/shared/")
	parts := strings.Split(strings.Trim(rest, "/"), "/")
	if len(parts) != 2 || parts[1] != "pull" {
		http.NotFound(w, r)
		return
	}
	sf, ok := s.findSharedFile(parts[0])
	if !ok {
		http.NotFound(w, r)
		return
	}
	safePath, err := ResolveSafeFile(filepath.Dir(sf.Path), sf.Path)
	if err != nil {
		http.Error(w, "forbidden file path", http.StatusForbidden)
		return
	}
	serveLocalFile(w, r, safePath)
}

func serveLocalFile(w http.ResponseWriter, r *http.Request, safePath string) {
	f, err := os.Open(safePath)
	if err != nil {
		http.NotFound(w, r)
		return
	}
	defer f.Close()

	info, err := f.Stat()
	if err != nil || info.IsDir() || !info.Mode().IsRegular() {
		http.Error(w, "file is not downloadable", http.StatusBadRequest)
		return
	}

	safeName := system.SanitizeFilename(filepath.Base(safePath))
	w.Header().Set("Content-Disposition", fmt.Sprintf(`attachment; filename="%s"`, safeName))
	http.ServeContent(w, r, safeName, info.ModTime(), f)
}

func (s *Server) handleEvents(w http.ResponseWriter, r *http.Request) {
	flusher, ok := w.(http.Flusher)
	if !ok {
		http.Error(w, "streaming unsupported", http.StatusInternalServerError)
		return
	}
	w.Header().Set("Content-Type", "text/event-stream")
	w.Header().Set("Cache-Control", "no-cache")
	w.Header().Set("Connection", "keep-alive")

	ch := make(sseClient, 8)
	s.mu.Lock()
	s.clients[ch] = struct{}{}
	s.mu.Unlock()
	defer func() {
		s.mu.Lock()
		if _, exists := s.clients[ch]; exists {
			delete(s.clients, ch)
			close(ch)
		}
		s.mu.Unlock()
	}()

	if initData, err := json.Marshal(s.BuildTaskViews()); err == nil {
		_, _ = fmt.Fprintf(w, "event: queue_changed\ndata: %s\n\n", initData)
		flusher.Flush()
	}
	if sharedData, err := json.Marshal(s.ListSharedFiles()); err == nil {
		_, _ = fmt.Fprintf(w, "event: shared_changed\ndata: %s\n\n", sharedData)
		flusher.Flush()
	}
	if shutData, err := json.Marshal(map[string]bool{"autoShutdown": s.Status().AutoShutdown}); err == nil {
		_, _ = fmt.Fprintf(w, "event: auto_shutdown_changed\ndata: %s\n\n", shutData)
		flusher.Flush()
	}

	keepAlive := time.NewTicker(15 * time.Second)
	defer keepAlive.Stop()

	for {
		select {
		case <-r.Context().Done():
			return
		case msg, open := <-ch:
			if !open {
				return
			}
			_, _ = fmt.Fprintf(w, "event: %s\ndata: %s\n\n", msg.event, msg.data)
			flusher.Flush()
		case <-keepAlive.C:
			_, _ = w.Write([]byte(": ping\n\n"))
			flusher.Flush()
		}
	}
}
