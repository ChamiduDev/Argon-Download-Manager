package system

import (
	"context"
	"crypto/rand"
	"crypto/subtle"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"net"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"flashget-go/internal/types"
)

// ExtensionServer listens on 127.0.0.1:<port> for browser extension health checks and link handoffs.
type ExtensionServer struct {
	mu             sync.Mutex
	port           int
	running        bool
	srv            *http.Server
	token          string
	allowedOrigins []string
	onAdd          func(reqs []types.Request) (types.AddResult, error)
}

func NewExtensionServer(onAdd func(reqs []types.Request) (types.AddResult, error)) *ExtensionServer {
	return &ExtensionServer{onAdd: onAdd}
}

// LoadOrCreateBridgeToken reads or generates a persistent 256-bit hex secret for extension authentication.
func LoadOrCreateBridgeToken(appDataDir string) string {
	tokPath := filepath.Join(appDataDir, "bridge.token")
	if raw, err := os.ReadFile(tokPath); err == nil {
		if t := strings.TrimSpace(string(raw)); len(t) >= 32 {
			return t
		}
	}
	b := make([]byte, 32)
	if _, err := rand.Read(b); err != nil {
		return ""
	}
	tok := hex.EncodeToString(b)
	_ = os.MkdirAll(appDataDir, 0o755)
	_ = os.WriteFile(tokPath, []byte(tok), 0o600)
	return tok
}

func (e *ExtensionServer) SetToken(token string) {
	e.mu.Lock()
	e.token = strings.TrimSpace(token)
	e.mu.Unlock()
}

func (e *ExtensionServer) Token() string {
	e.mu.Lock()
	defer e.mu.Unlock()
	return e.token
}

// SetAllowedOrigins configures allowed extension origins (comma/newline-separated
// full "chrome-extension://<id>" origins or bare extension IDs).
func (e *ExtensionServer) SetAllowedOrigins(raw string) {
	var list []string
	for _, part := range strings.FieldsFunc(raw, func(r rune) bool {
		return r == ',' || r == '\n' || r == '\r' || r == ' ' || r == '\t'
	}) {
		p := strings.TrimSpace(strings.ToLower(part))
		if p == "" {
			continue
		}
		if !strings.Contains(p, "://") {
			p = "chrome-extension://" + p
		}
		p = strings.TrimRight(p, "/")
		list = append(list, p)
	}
	e.mu.Lock()
	e.allowedOrigins = list
	e.mu.Unlock()
}

func (e *ExtensionServer) isAllowedOrigin(origin string) bool {
	if origin == "" {
		return true
	}
	u, err := url.Parse(strings.TrimSpace(origin))
	if err != nil || u.Host == "" {
		return false
	}
	scheme := strings.ToLower(u.Scheme)
	if scheme != "chrome-extension" && scheme != "moz-extension" && scheme != "extension" {
		return false
	}
	norm := scheme + "://" + strings.ToLower(u.Host)

	e.mu.Lock()
	allowed := append([]string(nil), e.allowedOrigins...)
	e.mu.Unlock()

	if len(allowed) == 0 {
		return true
	}
	for _, a := range allowed {
		if a == norm {
			return true
		}
	}
	return false
}

func (e *ExtensionServer) authorizeToken(r *http.Request) int {
	e.mu.Lock()
	expected := e.token
	e.mu.Unlock()
	if expected == "" {
		return http.StatusOK
	}
	got := strings.TrimSpace(r.Header.Get("X-Argon-Token"))
	if got == "" {
		return http.StatusUnauthorized
	}
	if subtle.ConstantTimeCompare([]byte(got), []byte(expected)) != 1 {
		return http.StatusForbidden
	}
	return http.StatusOK
}

func (e *ExtensionServer) Handler() http.Handler {
	mux := http.NewServeMux()
	withCORS := func(w http.ResponseWriter, r *http.Request) (handled bool) {
		origin := r.Header.Get("Origin")
		if origin != "" {
			if !e.isAllowedOrigin(origin) {
				http.Error(w, "forbidden origin", http.StatusForbidden)
				return true
			}
			w.Header().Set("Access-Control-Allow-Origin", origin)
			w.Header().Set("Vary", "Origin")
		}
		w.Header().Set("Access-Control-Allow-Methods", "GET, POST, OPTIONS")
		w.Header().Set("Access-Control-Allow-Headers", "Content-Type, X-Argon-Token")
		if r.Method == http.MethodOptions {
			w.WriteHeader(http.StatusNoContent)
			return true
		}
		return false
	}

	statusHandler := func(w http.ResponseWriter, r *http.Request) {
		if withCORS(w, r) {
			return
		}
		e.mu.Lock()
		p := e.port
		hasTok := e.token != ""
		e.mu.Unlock()
		if p == 0 {
			p = 6800
		}
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(map[string]any{
			"ok":           true,
			"connected":    true,
			"port":         p,
			"app":          "Argon Download Manager",
			"authRequired": hasTok,
		})
	}
	mux.HandleFunc("/health", statusHandler)
	mux.HandleFunc("/api/status", statusHandler)
	mux.HandleFunc("/api/downloads", func(w http.ResponseWriter, r *http.Request) {
		if withCORS(w, r) {
			return
		}
		if r.Method != http.MethodPost {
			http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
			return
		}
		if code := e.authorizeToken(r); code != http.StatusOK {
			http.Error(w, http.StatusText(code), code)
			return
		}
		r.Body = http.MaxBytesReader(w, r.Body, 1<<20)
		var req types.Request
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
			http.Error(w, "bad request", http.StatusBadRequest)
			return
		}
		if e.onAdd == nil {
			http.Error(w, "unavailable", http.StatusServiceUnavailable)
			return
		}
		res, err := e.onAdd([]types.Request{req})
		if err != nil {
			http.Error(w, err.Error(), http.StatusBadRequest)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(res)
	})
	return mux
}

func (e *ExtensionServer) Start(port int) {
	e.mu.Lock()
	defer e.mu.Unlock()
	if e.running && e.port == port {
		return
	}
	e.stopLocked()
	if port < 1024 || port > 65535 {
		port = 6800
	}

	addr := fmt.Sprintf("127.0.0.1:%d", port)
	ln, err := net.Listen("tcp", addr)
	if err != nil {
		e.running = false
		e.port = port
		return
	}
	srv := &http.Server{
		Handler:           e.Handler(),
		ReadHeaderTimeout: 5 * time.Second,
	}
	e.srv = srv
	e.port = port
	e.running = true
	go func() {
		_ = srv.Serve(ln)
	}()
}

func (e *ExtensionServer) Stop() {
	e.mu.Lock()
	defer e.mu.Unlock()
	e.stopLocked()
}

func (e *ExtensionServer) stopLocked() {
	if e.srv != nil {
		ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
		_ = e.srv.Shutdown(ctx)
		cancel()
		e.srv = nil
	}
	e.running = false
}

func (e *ExtensionServer) Status() types.ExtensionStatus {
	e.mu.Lock()
	defer e.mu.Unlock()
	return types.ExtensionStatus{
		Connected: e.running,
		Port:      e.port,
	}
}
