package companion

import (
	"context"
	"crypto/rand"
	"crypto/subtle"
	_ "embed"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"math/big"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"time"

	"flashget-go/internal/system"
	"flashget-go/internal/types"
)

//go:embed mobile_ui.html
var mobileUIHTML []byte

const (
	DefaultPort       = 6890
	sessionCookieName = "argon_lan_session"
	sessionTTL        = 12 * time.Hour
	maxLoginFailures  = 5
	loginWindow       = 1 * time.Minute
	maxUploadBytes    = 512 << 20 // 512 MB max upload per request
)

// Callbacks connects the companion server to the download manager without importing internal/engine.
type Callbacks struct {
	ListDownloads func() []types.Download
	AddDownload   func(url string) (types.AddResult, error)
	Pause         func(id string) error
	Resume        func(id string) error
	Delete        func(id string) error
	GetTask       func(id string) (types.Download, bool)
	SaveDir       func() string
	OnUpload        func(name, path string)
	SetAutoShutdown func(enabled bool) error
}

type Status struct {
	Enabled      bool   `json:"enabled"`
	Port         int    `json:"port"`
	LANIP        string `json:"lanIp"`
	URL          string `json:"url"`
	PIN          string `json:"pin"`
	PinRequired  bool   `json:"pinRequired"`
	Theme        string `json:"theme"`
	AccentColor  string `json:"accentColor"`
	AutoShutdown bool   `json:"autoShutdown"`
}

type SharedFile struct {
	ID   string `json:"id"`
	Name string `json:"name"`
	Size int64  `json:"size"`
	Path string `json:"-"`
}

type UploadedFile struct {
	Name    string `json:"name"`
	Size    int64  `json:"size"`
	ModTime int64  `json:"modTime"`
}

type TaskView struct {
	ID         string  `json:"id"`
	Name       string  `json:"name"`
	Status     string  `json:"status"`
	Size       int64   `json:"size"`
	Downloaded int64   `json:"downloaded"`
	Speed      float64 `json:"speed"`
	CanPull    bool    `json:"canPull"`
}

type loginAttempt struct {
	fails     int
	windowEnd time.Time
}

type sseClient chan sseMessage

type sseMessage struct {
	event string
	data  []byte
}

type Server struct {
	mu          sync.Mutex
	cb          Callbacks
	enabled     bool
	port        int
	pin         string
	pinRequired bool
	theme        string
	accentColor  string
	autoShutdown bool
	srv          *http.Server
	sessions    map[string]time.Time
	attempts    map[string]loginAttempt
	clients     map[sseClient]struct{}
	lastEmit    map[string]time.Time
	shared      []SharedFile
}

func NewServer(cb Callbacks) *Server {
	s := &Server{
		cb:          cb,
		port:        DefaultPort,
		theme:       "dark",
		accentColor: "#3b6cf6",
		sessions:    make(map[string]time.Time),
		attempts:    make(map[string]loginAttempt),
		clients:     make(map[sseClient]struct{}),
		lastEmit:    make(map[string]time.Time),
	}
	s.pin = generate6DigitPIN()
	return s
}

func generate6DigitPIN() string {
	n, err := rand.Int(rand.Reader, big.NewInt(1000000))
	if err != nil {
		return "482910"
	}
	return fmt.Sprintf("%06d", n.Int64())
}

func randomToken(nBytes int) string {
	b := make([]byte, nBytes)
	if _, err := rand.Read(b); err != nil {
		return fmt.Sprintf("%d", time.Now().UnixNano())
	}
	return hex.EncodeToString(b)
}

// DetectLANIP returns the first non-loopback RFC1918 private IPv4 address (192.168.x.x, 10.x.x.x, 172.16-31.x.x).
func DetectLANIP() string {
	ifaces, err := net.Interfaces()
	if err != nil {
		return "127.0.0.1"
	}
	var fallback string
	for _, iface := range ifaces {
		if iface.Flags&net.FlagUp == 0 || iface.Flags&net.FlagLoopback != 0 {
			continue
		}
		addrs, err := iface.Addrs()
		if err != nil {
			continue
		}
		for _, a := range addrs {
			ipNet, ok := a.(*net.IPNet)
			if !ok {
				continue
			}
			ip4 := ipNet.IP.To4()
			if ip4 == nil || ip4.IsLoopback() {
				continue
			}
			if isPrivateRFC1918(ip4) {
				if ip4[0] == 192 && ip4[1] == 168 {
					return ip4.String()
				}
				if fallback == "" {
					fallback = ip4.String()
				}
			}
		}
	}
	if fallback != "" {
		return fallback
	}
	return "127.0.0.1"
}

func isPrivateRFC1918(ip net.IP) bool {
	if ip[0] == 10 {
		return true
	}
	if ip[0] == 172 && ip[1] >= 16 && ip[1] <= 31 {
		return true
	}
	if ip[0] == 192 && ip[1] == 168 {
		return true
	}
	return false
}

func (s *Server) SetEnabled(enabled bool, port int) error {
	s.mu.Lock()
	defer s.mu.Unlock()

	if port < 1024 || port > 65535 {
		port = DefaultPort
	}
	if !enabled {
		s.stopLocked()
		s.port = port
		return nil
	}
	if s.enabled && s.port == port && s.srv != nil {
		return nil
	}
	s.stopLocked()

	addr := fmt.Sprintf("0.0.0.0:%d", port)
	ln, err := net.Listen("tcp", addr)
	if err != nil {
		return fmt.Errorf("listen %s: %w", addr, err)
	}
	srv := &http.Server{
		Handler:           s.Handler(),
		ReadHeaderTimeout: 5 * time.Second,
	}
	s.srv = srv
	s.port = port
	s.enabled = true
	go func() {
		_ = srv.Serve(ln)
	}()
	return nil
}

func (s *Server) Stop() {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.stopLocked()
}

func (s *Server) stopLocked() {
	if s.srv != nil {
		ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
		_ = s.srv.Shutdown(ctx)
		cancel()
		s.srv = nil
	}
	for ch := range s.clients {
		close(ch)
		delete(s.clients, ch)
	}
	s.enabled = false
}

func (s *Server) SetPinRequired(required bool) Status {
	s.mu.Lock()
	s.pinRequired = required
	s.sessions = make(map[string]time.Time)
	s.mu.Unlock()

	if data, err := json.Marshal(map[string]bool{"pinRequired": required}); err == nil {
		s.BroadcastEvent("auth_mode_changed", data)
	}
	return s.Status()
}

func (s *Server) isPinRequired() bool {
	s.mu.Lock()
	req := s.pinRequired
	s.mu.Unlock()
	return req
}

func (s *Server) SetAutoShutdown(enabled bool) {
	s.mu.Lock()
	changed := s.autoShutdown != enabled
	s.autoShutdown = enabled
	s.mu.Unlock()

	if changed {
		if data, err := json.Marshal(map[string]bool{"autoShutdown": enabled}); err == nil {
			s.BroadcastEvent("auto_shutdown_changed", data)
		}
	}
}

func (s *Server) SetTheme(theme, accentColor string) {
	if theme != "light" && theme != "dark" {
		theme = "dark"
	}
	accentColor = strings.TrimSpace(accentColor)
	if !strings.HasPrefix(accentColor, "#") || (len(accentColor) != 4 && len(accentColor) != 7) {
		accentColor = "#3b6cf6"
	}
	s.mu.Lock()
	changed := s.theme != theme || !strings.EqualFold(s.accentColor, accentColor)
	s.theme = theme
	s.accentColor = accentColor
	s.mu.Unlock()

	if changed {
		if data, err := json.Marshal(map[string]string{
			"theme":       theme,
			"accentColor": accentColor,
		}); err == nil {
			s.BroadcastEvent("theme_changed", data)
		}
	}
}

func (s *Server) RotatePIN() Status {
	s.mu.Lock()
	s.pin = generate6DigitPIN()
	s.sessions = make(map[string]time.Time)
	s.mu.Unlock()
	return s.Status()
}

func (s *Server) Status() Status {
	s.mu.Lock()
	enabled := s.enabled
	port := s.port
	pin := s.pin
	pinReq := s.pinRequired
	theme := s.theme
	accent := s.accentColor
	autoShut := s.autoShutdown
	s.mu.Unlock()

	ip := DetectLANIP()
	u := fmt.Sprintf("http://%s:%d", ip, port)
	return Status{
		Enabled:      enabled,
		Port:         port,
		LANIP:        ip,
		URL:          u,
		PIN:          pin,
		PinRequired:  pinReq,
		Theme:        theme,
		AccentColor:  accent,
		AutoShutdown: autoShut,
	}
}

func (s *Server) QRSVG() (string, error) {
	st := s.Status()
	return GenerateQRSVG(st.URL)
}

func (s *Server) ShareFile(rawPath string) ([]SharedFile, error) {
	abs, err := filepath.Abs(strings.TrimSpace(rawPath))
	if err != nil {
		return nil, err
	}
	resolved, err := filepath.EvalSymlinks(abs)
	if err != nil {
		return nil, err
	}
	info, err := os.Stat(resolved)
	if err != nil {
		return nil, err
	}
	if info.IsDir() || !info.Mode().IsRegular() {
		return nil, fmt.Errorf("only regular files can be shared")
	}

	s.mu.Lock()
	for _, sf := range s.shared {
		if strings.EqualFold(sf.Path, resolved) {
			list := append([]SharedFile(nil), s.shared...)
			s.mu.Unlock()
			return list, nil
		}
	}
	sf := SharedFile{
		ID:   randomToken(8),
		Name: system.SanitizeFilename(filepath.Base(resolved)),
		Size: info.Size(),
		Path: resolved,
	}
	s.shared = append([]SharedFile{sf}, s.shared...)
	list := append([]SharedFile(nil), s.shared...)
	s.mu.Unlock()

	if data, err := json.Marshal(list); err == nil {
		s.BroadcastEvent("shared_changed", data)
	}
	return list, nil
}

func (s *Server) ListSharedFiles() []SharedFile {
	s.mu.Lock()
	defer s.mu.Unlock()
	if len(s.shared) == 0 {
		return []SharedFile{}
	}
	return append([]SharedFile(nil), s.shared...)
}

func (s *Server) RemoveSharedFile(id string) []SharedFile {
	s.mu.Lock()
	next := make([]SharedFile, 0, len(s.shared))
	for _, sf := range s.shared {
		if sf.ID != id {
			next = append(next, sf)
		}
	}
	s.shared = next
	list := append([]SharedFile(nil), s.shared...)
	s.mu.Unlock()

	if data, err := json.Marshal(list); err == nil {
		s.BroadcastEvent("shared_changed", data)
	}
	return list
}

func (s *Server) findSharedFile(id string) (SharedFile, bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	for _, sf := range s.shared {
		if sf.ID == id {
			return sf, true
		}
	}
	return SharedFile{}, false
}

// ListUploadedFiles returns regular files inside <saveDir>/CompanionUploads, newest first.
func ListUploadedFiles(saveDir string) []UploadedFile {
	if strings.TrimSpace(saveDir) == "" {
		return []UploadedFile{}
	}
	upDir := filepath.Join(saveDir, "CompanionUploads")
	entries, err := os.ReadDir(upDir)
	if err != nil {
		return []UploadedFile{}
	}
	out := make([]UploadedFile, 0, len(entries))
	for _, e := range entries {
		if e.IsDir() {
			continue
		}
		info, err := e.Info()
		if err != nil || !info.Mode().IsRegular() {
			continue
		}
		out = append(out, UploadedFile{
			Name:    e.Name(),
			Size:    info.Size(),
			ModTime: info.ModTime().UnixMilli(),
		})
	}
	sort.Slice(out, func(i, j int) bool {
		return out[i].ModTime > out[j].ModTime
	})
	return out
}

func (s *Server) verifyPINAndCreateSession(remoteAddr, candidate string) (token string, rateLimited bool, ok bool) {
	ip := clientIP(remoteAddr)
	now := time.Now()

	s.mu.Lock()
	defer s.mu.Unlock()

	att := s.attempts[ip]
	if now.Before(att.windowEnd) && att.fails >= maxLoginFailures {
		return "", true, false
	}
	if now.After(att.windowEnd) {
		att = loginAttempt{windowEnd: now.Add(loginWindow)}
	}

	if subtle.ConstantTimeCompare([]byte(strings.TrimSpace(candidate)), []byte(s.pin)) != 1 {
		att.fails++
		s.attempts[ip] = att
		return "", false, false
	}

	delete(s.attempts, ip)
	tok := randomToken(24)
	s.sessions[tok] = now.Add(sessionTTL)
	return tok, false, true
}

func (s *Server) isValidSession(r *http.Request) bool {
	c, err := r.Cookie(sessionCookieName)
	if err != nil || c.Value == "" {
		return false
	}
	now := time.Now()
	s.mu.Lock()
	defer s.mu.Unlock()
	exp, ok := s.sessions[c.Value]
	if !ok {
		return false
	}
	if now.After(exp) {
		delete(s.sessions, c.Value)
		return false
	}
	return true
}

func (s *Server) deleteSession(r *http.Request) {
	c, err := r.Cookie(sessionCookieName)
	if err != nil || c.Value == "" {
		return
	}
	s.mu.Lock()
	delete(s.sessions, c.Value)
	s.mu.Unlock()
}

func clientIP(remoteAddr string) string {
	host, _, err := net.SplitHostPort(remoteAddr)
	if err == nil && host != "" {
		return host
	}
	return remoteAddr
}

// BroadcastEvent pushes an SSE update to connected mobile clients, throttling task_updated to ~500ms.
func (s *Server) BroadcastEvent(eventType string, payload []byte) {
	now := time.Now()
	s.mu.Lock()
	if !s.enabled || len(s.clients) == 0 {
		s.mu.Unlock()
		return
	}
	if eventType == "task_updated" {
		if prev, ok := s.lastEmit[eventType]; ok && now.Sub(prev) < 500*time.Millisecond {
			s.mu.Unlock()
			return
		}
	}
	s.lastEmit[eventType] = now
	msg := sseMessage{event: eventType, data: payload}
	for ch := range s.clients {
		select {
		case ch <- msg:
		default:
		}
	}
	s.mu.Unlock()
}
