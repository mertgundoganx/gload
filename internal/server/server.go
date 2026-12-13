package server

import (
	"context"
	"encoding/json"
	"fmt"
	"io/fs"
	"net"
	"net/http"
	"net/http/pprof"
	"os"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/mertgundoganx/gload/v2/internal/auth"
	"github.com/mertgundoganx/gload/v2/internal/logger"
	"github.com/mertgundoganx/gload/v2/internal/prom"
	"github.com/mertgundoganx/gload/v2/internal/runner"
	"github.com/mertgundoganx/gload/v2/internal/storage"
	"github.com/mertgundoganx/gload/v2/web"

	"github.com/coder/websocket"
	"github.com/coder/websocket/wsjson"
)

// AppVersion is set from main to expose via the /api/version endpoint.
var AppVersion = "2.0.0"

type runState struct {
	runner   *runner.Runner
	cancel   context.CancelFunc
	duration time.Duration
	kind     string // "" for a normal test, "capacity" for a capacity probe
}

// Server holds all state for the web UI backend.
type Server struct {
	mu           sync.RWMutex
	store        *storage.Storage
	runs         map[int64]*runState
	queueMu      sync.Mutex // guards queueRunning
	queueRunning bool
	startTime    time.Time
	broadcast    *broadcastHub
	guard        *auth.Guard
	// workerToken is presented to distributed workers (GLOAD_WORKER_TOKEN,
	// falling back to GLOAD_TOKEN).
	workerToken string
	// shuttingDown rejects new test starts once a graceful shutdown begins.
	shuttingDown bool
	// runWG tracks every in-flight run (including saving its result), so
	// shutdown can wait for results to be persisted before closing the DB.
	runWG sync.WaitGroup
}

// broadcastHub manages WebSocket connections for real-time event broadcasting.
type broadcastHub struct {
	mu      sync.RWMutex
	clients map[*websocket.Conn]bool
}

func newBroadcastHub() *broadcastHub {
	return &broadcastHub{clients: make(map[*websocket.Conn]bool)}
}

func (h *broadcastHub) add(conn *websocket.Conn) {
	h.mu.Lock()
	h.clients[conn] = true
	h.mu.Unlock()
}

func (h *broadcastHub) remove(conn *websocket.Conn) {
	h.mu.Lock()
	delete(h.clients, conn)
	h.mu.Unlock()
}

func (h *broadcastHub) send(event string, data interface{}) {
	msg := map[string]interface{}{"event": event, "data": data}

	// Snapshot the clients, then write without holding the lock and to all
	// clients in parallel: one slow client must neither delay the others nor
	// block connects/disconnects (which need the write lock).
	h.mu.RLock()
	clients := make([]*websocket.Conn, 0, len(h.clients))
	for conn := range h.clients {
		clients = append(clients, conn)
	}
	h.mu.RUnlock()

	var wg sync.WaitGroup
	for _, conn := range clients {
		wg.Add(1)
		go func() {
			defer wg.Done()
			ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
			defer cancel()
			if err := wsjson.Write(ctx, conn, msg); err != nil {
				h.remove(conn)
				conn.Close(websocket.StatusGoingAway, "")
			}
		}()
	}
	wg.Wait()
}

// wsAcceptOptions returns AcceptOptions for WebSocket upgrades. By default the
// underlying library enforces a same-origin check (Origin host must match the
// Host header), preventing cross-site WebSocket hijacking. Additional allowed
// origins can be supplied via the GLOAD_WS_ORIGINS env var (comma-separated
// host patterns), and setting it to "*" disables the check entirely.
func wsAcceptOptions() *websocket.AcceptOptions {
	origins := os.Getenv("GLOAD_WS_ORIGINS")
	if origins == "" {
		return &websocket.AcceptOptions{}
	}
	if strings.TrimSpace(origins) == "*" {
		return &websocket.AcceptOptions{InsecureSkipVerify: true}
	}
	var patterns []string
	for _, o := range strings.Split(origins, ",") {
		if o = strings.TrimSpace(o); o != "" {
			patterns = append(patterns, o)
		}
	}
	return &websocket.AcceptOptions{OriginPatterns: patterns}
}

// New creates a new Server backed by the given storage. Authentication is
// taken from GLOAD_TOKEN (none when unset) and extra Host names from
// GLOAD_ALLOWED_HOSTS.
func New(store *storage.Storage) *Server {
	return &Server{
		store:       store,
		runs:        make(map[int64]*runState),
		startTime:   time.Now(),
		broadcast:   newBroadcastHub(),
		guard:       auth.New(auth.TokenFromEnv(), auth.AllowedHostsFromEnv()),
		workerToken: auth.WorkerTokenFromEnv(),
	}
}

// SetToken replaces the access token ("" disables authentication).
func (s *Server) SetToken(token string) {
	s.guard = auth.New(token, auth.AllowedHostsFromEnv())
}

// publicPath reports endpoints reachable without authentication: the login
// page and its assets, plus the probe/scrape endpoints (which expose only
// aggregate, non-sensitive data to unauthenticated callers).
func publicPath(path string) bool {
	switch path {
	case "/login", "/health", "/ready", "/metrics":
		return true
	}
	return strings.HasPrefix(path, "/static/")
}

// unauthorized answers API calls with 401 and sends browsers to the login page.
func unauthorized(w http.ResponseWriter, r *http.Request) {
	if r.URL.Path == "/" {
		http.Redirect(w, r, "/login", http.StatusSeeOther)
		return
	}
	writeJSON(w, http.StatusUnauthorized, map[string]string{"error": "unauthorized"})
}

// CreateHTTPServer creates and returns an *http.Server with all routes
// registered, listening on bind:port.
func (s *Server) CreateHTTPServer(bind string, port int) (*http.Server, error) {
	mux := http.NewServeMux()

	// Static files from the embedded FS, with ETags (embedded files carry no
	// modification time) so browsers revalidate cheaply instead of
	// re-downloading app.js on every load.
	staticFS, err := fs.Sub(web.Assets, "static")
	if err != nil {
		return nil, fmt.Errorf("embedded static fs: %w", err)
	}
	static, err := newStaticHandler(staticFS)
	if err != nil {
		return nil, err
	}
	mux.Handle("/static/", http.StripPrefix("/static/", static))

	// Pages
	mux.HandleFunc("/", s.handleIndex)
	mux.HandleFunc("/login", s.handleLogin)
	mux.HandleFunc("/logout", s.handleLogout)

	// API
	mux.HandleFunc("/api/templates", s.handleTemplates)
	mux.HandleFunc("/api/ws/events", s.handleBroadcast)
	mux.HandleFunc("/api/patterns", s.handlePatterns)
	mux.HandleFunc("/api/settings/test-notification", s.handleTestNotification)
	mux.HandleFunc("/api/settings/purge-now", s.handlePurgeNow)
	mux.HandleFunc("/api/settings", s.handleSettings)
	mux.HandleFunc("/api/workers/test", s.handleTestWorkers)
	mux.HandleFunc("/api/queue/bulk-add", s.handleBulkQueueAdd)
	mux.HandleFunc("/api/queue", s.handleQueue)
	mux.HandleFunc("/api/queue/", s.handleQueueRoute)
	mux.HandleFunc("/api/services/bulk-delete", s.handleBulkDelete)
	mux.HandleFunc("/api/services/export", s.handleExport)
	mux.HandleFunc("/api/services/import", s.handleImport)
	mux.HandleFunc("/api/services", s.handleServices)
	mux.HandleFunc("/api/services/", s.handleServiceRoute)
	mux.HandleFunc("/api/schedules", s.handleSchedules)
	mux.HandleFunc("/api/schedules/", s.handleScheduleRoute)
	mux.HandleFunc("/api/workers", s.handleWorkers)
	mux.HandleFunc("/api/plugins", s.handlePlugins)
	mux.HandleFunc("/api/workspaces", s.handleWorkspaces)
	mux.HandleFunc("/api/workspaces/", s.handleWorkspaceRoute)
	mux.HandleFunc("/api/version", s.handleVersion)
	mux.HandleFunc("/api/compare-report", s.handleCompareReport)
	mux.HandleFunc("/metrics", prom.Handler())
	mux.HandleFunc("/health", s.handleHealth)
	mux.HandleFunc("/ready", s.handleReady)

	// pprof profiling endpoints — disabled by default; opt in with
	// GLOAD_PPROF=1 since they expose internal state and allow expensive
	// CPU/heap profiling to be triggered by anyone who can reach the server.
	if os.Getenv("GLOAD_PPROF") == "1" {
		mux.HandleFunc("/debug/pprof/", pprof.Index)
		mux.HandleFunc("/debug/pprof/cmdline", pprof.Cmdline)
		mux.HandleFunc("/debug/pprof/profile", pprof.Profile)
		mux.HandleFunc("/debug/pprof/symbol", pprof.Symbol)
		mux.HandleFunc("/debug/pprof/trace", pprof.Trace)
		logger.Info("pprof profiling endpoints enabled")
	}

	addr := net.JoinHostPort(bind, strconv.Itoa(port))
	logger.Info("web server listening", logger.Fields("addr", addr, "auth", s.guard.Enabled()))
	handler := securityHeaders(s.guard.Middleware(limitBody(gzipMiddleware(mux)), publicPath, unauthorized))
	return &http.Server{
		Addr:              addr,
		Handler:           handler,
		ReadHeaderTimeout: 10 * time.Second,
		IdleTimeout:       120 * time.Second,
	}, nil
}

// BeginShutdown stops new tests (manual, queued or scheduled) from starting.
func (s *Server) BeginShutdown() {
	s.mu.Lock()
	s.shuttingDown = true
	s.mu.Unlock()
}

// isShuttingDown reports whether a graceful shutdown is in progress.
func (s *Server) isShuttingDown() bool {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return s.shuttingDown
}

// WaitForTests waits for all running tests to complete or the context to
// expire. On expiry it cancels the remaining runs and still waits (briefly)
// for their partial results to be saved, so the database is not closed under
// them.
func (s *Server) WaitForTests(ctx context.Context) {
	ticker := time.NewTicker(500 * time.Millisecond)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			logger.Warn("timeout waiting for tests, stopping them")
			s.mu.Lock()
			for _, rs := range s.runs {
				rs.cancel()
			}
			s.mu.Unlock()
			done := make(chan struct{})
			go func() { s.runWG.Wait(); close(done) }()
			select {
			case <-done:
			case <-time.After(10 * time.Second):
				logger.Warn("timed out waiting for cancelled tests to save their results")
			}
			return
		case <-ticker.C:
			s.mu.RLock()
			count := len(s.runs)
			s.mu.RUnlock()
			if count == 0 {
				s.runWG.Wait() // results of just-finished runs are being saved
				logger.Info("all tests completed, shutting down")
				return
			}
			logger.Info("waiting for running tests to complete", logger.Fields("count", count))
		}
	}
}

// ---------- handlers ----------

func (s *Server) handleIndex(w http.ResponseWriter, r *http.Request) {
	if r.URL.Path != "/" {
		http.NotFound(w, r)
		return
	}
	data, err := web.Assets.ReadFile("templates/index.html")
	w.Header().Set("Cache-Control", "no-cache")
	if err != nil {
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		fmt.Fprint(w, `<!DOCTYPE html><html><head><title>gload</title></head><body><h1>gload web UI</h1><p>Place your template at web/templates/index.html</p></body></html>`)
		return
	}
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.Write(data)
}

// ---------- Broadcast WebSocket ----------

func (s *Server) handleBroadcast(w http.ResponseWriter, r *http.Request) {
	conn, err := websocket.Accept(w, r, wsAcceptOptions())
	if err != nil {
		return
	}

	s.broadcast.add(conn)
	defer func() {
		s.broadcast.remove(conn)
		conn.Close(websocket.StatusNormalClosure, "")
	}()

	// Keep connection alive — read messages (we don't expect any, but need to consume)
	ctx := conn.CloseRead(r.Context())
	<-ctx.Done()
}

func writeJSON(w http.ResponseWriter, status int, v interface{}) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	json.NewEncoder(w).Encode(v)
}

// ---------- retention worker ----------

// StartRetentionWorker starts a background goroutine that periodically purges
// old test results based on the "retention_days" setting.
func (s *Server) StartRetentionWorker() {
	go func() {
		ticker := time.NewTicker(1 * time.Hour)
		defer ticker.Stop()
		for range ticker.C {
			retentionDays, _ := s.store.GetSetting("retention_days")
			days := 0
			if retentionDays != "" {
				fmt.Sscanf(retentionDays, "%d", &days)
			}
			if days > 0 {
				cutoff := time.Now().AddDate(0, 0, -days)
				deleted, err := s.store.PurgeOldResults(cutoff)
				if err != nil {
					logger.Error("retention purge failed", logger.Fields("error", err.Error()))
				} else if deleted > 0 {
					logger.Info("retention purge complete", logger.Fields("deleted", deleted, "days", days))
				}
			}
		}
	}()
}
