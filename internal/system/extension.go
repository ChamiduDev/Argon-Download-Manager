package system

import (
	"context"
	"encoding/json"
	"fmt"
	"net"
	"net/http"
	"sync"
	"time"

	"flashget-go/internal/types"
)

// ExtensionServer listens on 127.0.0.1:<port> for browser extension health checks and link handoffs.
type ExtensionServer struct {
	mu      sync.Mutex
	port    int
	running bool
	srv     *http.Server
	onAdd   func(reqs []types.Request) (types.AddResult, error)
}

func NewExtensionServer(onAdd func(reqs []types.Request) (types.AddResult, error)) *ExtensionServer {
	return &ExtensionServer{onAdd: onAdd}
}

func (e *ExtensionServer) Handler() http.Handler {
	mux := http.NewServeMux()
	withCORS := func(w http.ResponseWriter, r *http.Request) bool {
		w.Header().Set("Access-Control-Allow-Origin", "*")
		w.Header().Set("Access-Control-Allow-Methods", "GET, POST, OPTIONS")
		w.Header().Set("Access-Control-Allow-Headers", "Content-Type")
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
		e.mu.Unlock()
		if p == 0 {
			p = 6800
		}
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(map[string]any{
			"ok":        true,
			"connected": true,
			"port":      p,
			"app":       "Argon Download Manager",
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
