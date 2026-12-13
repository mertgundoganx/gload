package worker

import (
	"context"
	"encoding/json"
	"log"
	"net"
	"net/http"
	"strconv"
	"sync"
	"time"

	"github.com/mertgundoganx/gload/v2/internal/auth"
	"github.com/mertgundoganx/gload/v2/internal/runner"
	"github.com/mertgundoganx/gload/v2/pkg/config"
)

// maxConfigBody caps the size of a test configuration sent by a coordinator.
const maxConfigBody = 10 << 20 // 10 MiB

// WorkerServer handles incoming test requests from a coordinator.
type WorkerServer struct {
	mu      sync.Mutex
	running *runner.Runner
	cancel  context.CancelFunc
	guard   *auth.Guard
}

// NewWorkerServer creates a new WorkerServer. token ("" for none) must be
// presented by the coordinator as a bearer token.
func NewWorkerServer(token string) *WorkerServer {
	return &WorkerServer{guard: auth.New(token, auth.AllowedHostsFromEnv())}
}

// Handler returns the worker's HTTP handler with authentication applied.
func (ws *WorkerServer) Handler() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("POST /worker/run", ws.handleRun)
	mux.HandleFunc("GET /worker/status", ws.handleStatus)
	mux.HandleFunc("POST /worker/stop", ws.handleStop)
	mux.HandleFunc("GET /worker/health", func(w http.ResponseWriter, r *http.Request) {
		writeJSON(w, map[string]string{"status": "ok"})
	})
	public := func(path string) bool { return path == "/worker/health" }
	unauthorized := func(w http.ResponseWriter, r *http.Request) {
		http.Error(w, "unauthorized", http.StatusUnauthorized)
	}
	return ws.guard.Middleware(mux, public, unauthorized)
}

// ListenAndServe starts the worker HTTP server on bind:port (HTTPS when
// certFile and keyFile are set).
func (ws *WorkerServer) ListenAndServe(bind string, port int, certFile, keyFile string) error {
	addr := net.JoinHostPort(bind, strconv.Itoa(port))
	srv := &http.Server{
		Addr:              addr,
		Handler:           ws.Handler(),
		ReadHeaderTimeout: 10 * time.Second,
		ReadTimeout:       30 * time.Second,
		IdleTimeout:       120 * time.Second,
	}
	log.Printf("gload worker listening on %s (auth: %v)", addr, ws.guard.Enabled())
	if certFile != "" {
		return srv.ListenAndServeTLS(certFile, keyFile)
	}
	return srv.ListenAndServe()
}

func (ws *WorkerServer) handleRun(w http.ResponseWriter, r *http.Request) {
	var cfg config.Config
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, maxConfigBody)).Decode(&cfg); err != nil {
		http.Error(w, "invalid config: "+err.Error(), http.StatusBadRequest)
		return
	}
	// A worker is driven by a remote coordinator: never let it serve or run
	// another worker, and refuse load shapes that could exhaust this host.
	cfg.WebMode, cfg.WorkerMode, cfg.Workers = false, false, nil
	cfg.NoUI = true
	if err := cfg.Validate(); err != nil {
		http.Error(w, "invalid config: "+err.Error(), http.StatusBadRequest)
		return
	}

	run := runner.New(&cfg)
	if err := run.InitErr(); err != nil {
		run.Close()
		http.Error(w, "invalid config: "+err.Error(), http.StatusBadRequest)
		return
	}

	ws.mu.Lock()
	if ws.running != nil {
		ws.mu.Unlock()
		run.Close()
		http.Error(w, "already running", http.StatusConflict)
		return
	}

	ctx, cancel := context.WithCancel(context.Background())
	ws.running = run
	ws.cancel = cancel
	ws.mu.Unlock()

	go func() {
		run.Run(ctx)
		cancel()
		// Release idle keep-alive connections and protocol plugin resources.
		run.Close()
		ws.mu.Lock()
		ws.running = nil
		ws.cancel = nil
		ws.mu.Unlock()
	}()

	writeJSON(w, map[string]string{"status": "started"})
}

func (ws *WorkerServer) handleStatus(w http.ResponseWriter, r *http.Request) {
	ws.mu.Lock()
	run := ws.running
	ws.mu.Unlock()

	if run == nil {
		writeJSON(w, map[string]string{"status": "idle"})
		return
	}

	snap := run.Metrics.Snapshot()
	writeJSON(w, map[string]interface{}{
		"status":         "running",
		"total_reqs":     snap.TotalReqs,
		"rps":            snap.RPS,
		"errors":         snap.Errors,
		"avg_latency_ms": float64(snap.AvgLatency.Microseconds()) / 1000,
	})
}

func (ws *WorkerServer) handleStop(w http.ResponseWriter, r *http.Request) {
	ws.mu.Lock()
	if ws.cancel != nil {
		ws.cancel()
	}
	ws.mu.Unlock()
	writeJSON(w, map[string]string{"status": "stopped"})
}

func writeJSON(w http.ResponseWriter, v interface{}) {
	w.Header().Set("Content-Type", "application/json")
	if err := json.NewEncoder(w).Encode(v); err != nil {
		log.Printf("worker: write response: %v", err)
	}
}
