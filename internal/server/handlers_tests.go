package server

import (
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/mertgundoganx/gload/v2/internal/logger"
	"github.com/mertgundoganx/gload/v2/pkg/config"

	"github.com/coder/websocket"
	"github.com/coder/websocket/wsjson"
)

// ---------- Run / Stop / Stream ----------

func (s *Server) runService(w http.ResponseWriter, _ *http.Request, id int64) {
	svc, err := s.store.GetService(id)
	if err != nil || svc == nil {
		http.Error(w, "not found", http.StatusNotFound)
		return
	}
	cfg, assertions, err := serviceConfig(svc)
	if err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}
	_, err = s.launchRun(runSpec{
		id: id, svc: svc, cfg: cfg, assertions: assertions, duration: cfg.Duration,
		runCfg: RunConfigData{
			Type:        "manual",
			Concurrency: cfg.Concurrency,
			Duration:    svc.Duration,
			RPS:         cfg.RPS,
			ArrivalRate: cfg.ArrivalRate,
			ThinkTimeMs: svc.ThinkTimeMs,
		},
	})
	if err != nil {
		runError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]string{"status": "started"})
}

// runError maps a launchRun failure to an HTTP response.
func runError(w http.ResponseWriter, err error) {
	switch {
	case errors.Is(err, errAlreadyRunning):
		http.Error(w, err.Error(), http.StatusConflict)
	case errors.Is(err, errShuttingDown):
		http.Error(w, err.Error(), http.StatusServiceUnavailable)
	case errors.Is(err, errServiceGone):
		http.Error(w, err.Error(), http.StatusNotFound)
	default:
		http.Error(w, err.Error(), http.StatusBadRequest)
	}
}

func (s *Server) stopService(w http.ResponseWriter, _ *http.Request, id int64) {
	s.mu.Lock()
	rs, ok := s.runs[id]
	s.mu.Unlock()
	if !ok {
		http.Error(w, "no running test", http.StatusNotFound)
		return
	}
	rs.cancel()
	writeJSON(w, http.StatusOK, map[string]string{"status": "stopped"})
}

// liveTickInterval is how often live metrics are pushed to a watching client.
const liveTickInterval = 250 * time.Millisecond

func (s *Server) streamService(w http.ResponseWriter, r *http.Request, id int64) {
	flusher, ok := w.(http.Flusher)
	if !ok {
		http.Error(w, "streaming not supported", http.StatusInternalServerError)
		return
	}

	w.Header().Set("Content-Type", "text/event-stream")
	w.Header().Set("Cache-Control", "no-cache")
	w.Header().Set("Connection", "keep-alive")

	// Each tick merges the metric shards on the load-generating host, so keep
	// it modest: 4 Hz is smooth in the UI and the timeline itself is sampled
	// every 500ms. (The UI is same-origin; no CORS header is sent.)
	ticker := time.NewTicker(liveTickInterval)
	defer ticker.Stop()

	for {
		select {
		case <-r.Context().Done():
			return
		case <-ticker.C:
			s.mu.RLock()
			rs, running := s.runs[id]
			s.mu.RUnlock()

			if running {
				snap := rs.runner.Metrics.Snapshot()
				data, _ := json.Marshal(snapshotJSONWithProgress(snap, rs.duration))
				fmt.Fprintf(w, "event: metrics\ndata: %s\n\n", data)
				flusher.Flush()
			} else {
				// Test finished — send final snapshot from storage.
				last, err := s.store.GetLastResult(id)
				if err == nil && last != nil {
					dur := time.Duration(last.DurationMs * float64(time.Millisecond))
					sd := testResultToSnapshotWithProgress(last, dur)
					data, _ := json.Marshal(sd)
					fmt.Fprintf(w, "event: done\ndata: %s\n\n", data)
				} else {
					fmt.Fprintf(w, "event: done\ndata: {}\n\n")
				}
				flusher.Flush()
				return
			}
		}
	}
}

func (s *Server) wsService(w http.ResponseWriter, r *http.Request, id int64) {
	conn, err := websocket.Accept(w, r, wsAcceptOptions())
	if err != nil {
		http.Error(w, "websocket upgrade failed", http.StatusInternalServerError)
		return
	}
	defer conn.Close(websocket.StatusNormalClosure, "")

	ticker := time.NewTicker(liveTickInterval)
	defer ticker.Stop()

	ctx := conn.CloseRead(r.Context())

	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			s.mu.RLock()
			rs, running := s.runs[id]
			s.mu.RUnlock()

			if running {
				snap := rs.runner.Metrics.Snapshot()
				msg := map[string]interface{}{
					"event": "metrics",
					"data":  snapshotJSONWithProgress(snap, rs.duration),
				}
				wsjson.Write(ctx, conn, msg)
			} else {
				last, err := s.store.GetLastResult(id)
				if err == nil && last != nil {
					dur := time.Duration(last.DurationMs * float64(time.Millisecond))
					msg := map[string]interface{}{
						"event": "done",
						"data":  testResultToSnapshotWithProgress(last, dur),
					}
					wsjson.Write(ctx, conn, msg)
				} else {
					wsjson.Write(ctx, conn, map[string]string{"event": "done"})
				}
				return
			}
		}
	}
}

// ---------- Run Profile ----------

func (s *Server) runProfile(w http.ResponseWriter, r *http.Request, id int64) {
	svc, err := s.store.GetService(id)
	if err != nil || svc == nil {
		http.Error(w, "not found", http.StatusNotFound)
		return
	}

	var body struct {
		Name         string `json:"name"`
		ProfileIndex int    `json:"profile_index"`
	}
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
		http.Error(w, "invalid json: "+err.Error(), http.StatusBadRequest)
		return
	}

	var profiles []profileConfig
	if svc.Profiles == "" || svc.Profiles == "[]" {
		http.Error(w, "no profiles configured", http.StatusBadRequest)
		return
	}
	if err := json.Unmarshal([]byte(svc.Profiles), &profiles); err != nil {
		http.Error(w, "invalid profiles json: "+err.Error(), http.StatusBadRequest)
		return
	}

	// Select by name when provided, otherwise fall back to profile_index.
	idx := body.ProfileIndex
	if body.Name != "" {
		idx = -1
		for i, p := range profiles {
			if strings.EqualFold(p.Name, body.Name) {
				idx = i
				break
			}
		}
		if idx == -1 {
			http.Error(w, fmt.Sprintf("profile %q not found", body.Name), http.StatusBadRequest)
			return
		}
	}
	if idx < 0 || idx >= len(profiles) {
		http.Error(w, "invalid profile_index", http.StatusBadRequest)
		return
	}

	profile := profiles[idx]

	dur, err := time.ParseDuration(profile.Duration)
	if err != nil {
		http.Error(w, "invalid profile duration: "+err.Error(), http.StatusBadRequest)
		return
	}
	cfg, assertions, err := serviceConfig(svc)
	if err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}
	cfg.Concurrency = profile.Concurrency
	cfg.Duration = dur
	cfg.RPS = profile.RPS

	_, err = s.launchRun(runSpec{
		id: id, svc: svc, cfg: cfg, assertions: assertions, duration: dur,
		runCfg: RunConfigData{
			Type:        "profile",
			ProfileName: profile.Name,
			Concurrency: profile.Concurrency,
			Duration:    profile.Duration,
			RPS:         profile.RPS,
		},
	})
	if err != nil {
		runError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]string{"status": "started", "profile": profile.Name})
}

// ---------- Load Patterns ----------

// predefinedPatterns are ordered from lightest to heaviest, covering the full
// testing lifecycle: sanity → expected load → scaling → burst → breaking point
// → endurance. Each stage ramps the virtual-user count linearly from the
// previous stage's target to its own over the stage duration (a stage with the
// same target holds steady), so the descriptions match what actually runs.
var predefinedPatterns = []loadPattern{
	{
		Name:        "Smoke Test",
		Description: "A tiny load (5 users) to confirm the endpoint works before running anything heavy — your pre-flight sanity check.",
		Stages: []patternStage{
			{Duration: "15s", Target: 5, RPS: 0}, // ease up to 5
			{Duration: "45s", Target: 5, RPS: 0}, // hold
		},
	},
	{
		Name:        "Steady Load",
		Description: "Ramps to a production-like load and holds it for 10 minutes — confirms the system comfortably handles expected everyday traffic.",
		Stages: []patternStage{
			{Duration: "60s", Target: 100, RPS: 0},  // ramp 0 → 100
			{Duration: "600s", Target: 100, RPS: 0}, // hold expected load
			{Duration: "30s", Target: 0, RPS: 0},    // ramp down
		},
	},
	{
		Name:        "Ramp Up",
		Description: "A smooth linear ramp from zero to 500 users, then held — shows how latency and throughput evolve as load grows and how quickly the system provisions.",
		Stages: []patternStage{
			{Duration: "300s", Target: 500, RPS: 0}, // linear ramp 0 → 500 over 5 min
			{Duration: "120s", Target: 500, RPS: 0}, // hold at target
			{Duration: "30s", Target: 0, RPS: 0},    // ramp down
		},
	},
	{
		Name:        "Spike Test",
		Description: "Baseline traffic, then sudden spikes to 1000 users and back (flash sale, viral event) — tests burst handling and how fast it recovers. Two spikes check repeatability.",
		Stages: []patternStage{
			{Duration: "30s", Target: 50, RPS: 0},    // ramp to baseline
			{Duration: "10s", Target: 1000, RPS: 0},  // spike up (fast ramp)
			{Duration: "120s", Target: 1000, RPS: 0}, // hold the spike
			{Duration: "20s", Target: 50, RPS: 0},    // drop back
			{Duration: "60s", Target: 50, RPS: 0},    // recover at baseline
			{Duration: "10s", Target: 1000, RPS: 0},  // second spike
			{Duration: "120s", Target: 1000, RPS: 0}, // hold
			{Duration: "30s", Target: 0, RPS: 0},     // ramp down
		},
	},
	{
		Name:        "Stress Test",
		Description: "Steps the load up level by level (200 → 500 → 1000 → 2000), holding at each, to find the breaking point and watch degradation set in.",
		Stages: []patternStage{
			{Duration: "30s", Target: 200, RPS: 0},
			{Duration: "60s", Target: 200, RPS: 0},
			{Duration: "30s", Target: 500, RPS: 0},
			{Duration: "60s", Target: 500, RPS: 0},
			{Duration: "30s", Target: 1000, RPS: 0},
			{Duration: "60s", Target: 1000, RPS: 0},
			{Duration: "30s", Target: 2000, RPS: 0},
			{Duration: "60s", Target: 2000, RPS: 0},
			{Duration: "30s", Target: 0, RPS: 0},
		},
	},
	{
		Name:        "Soak Test",
		Description: "Holds a moderate load for 30 minutes — surfaces slow problems: memory leaks, connection-pool exhaustion, and gradual degradation over time.",
		Stages: []patternStage{
			{Duration: "60s", Target: 100, RPS: 0},   // ramp up
			{Duration: "1800s", Target: 100, RPS: 0}, // 30 min steady
			{Duration: "60s", Target: 0, RPS: 0},     // ramp down
		},
	},
}

func (s *Server) handlePatterns(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	writeJSON(w, http.StatusOK, predefinedPatterns)
}

func (s *Server) runPattern(w http.ResponseWriter, r *http.Request, id int64) {
	svc, err := s.store.GetService(id)
	if err != nil || svc == nil {
		http.Error(w, "not found", http.StatusNotFound)
		return
	}

	var body struct {
		PatternName string         `json:"pattern_name"`
		Stages      []patternStage `json:"stages"`
		OpenModel   bool           `json:"open_model"` // stage targets are arrival rate (req/s), not concurrency
	}
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
		http.Error(w, "invalid json: "+err.Error(), http.StatusBadRequest)
		return
	}

	var stages []patternStage

	if len(body.Stages) > 0 {
		stages = body.Stages
	} else if body.PatternName != "" {
		for _, p := range predefinedPatterns {
			if p.Name == body.PatternName {
				stages = p.Stages
				break
			}
		}
		if stages == nil {
			http.Error(w, "unknown pattern: "+body.PatternName, http.StatusBadRequest)
			return
		}
	} else {
		http.Error(w, "pattern_name or stages required", http.StatusBadRequest)
		return
	}

	// Convert pattern stages to config stages.
	var configStages []config.Stage
	var totalDuration time.Duration
	for _, ps := range stages {
		dur, err := time.ParseDuration(ps.Duration)
		if err != nil {
			http.Error(w, "invalid stage duration: "+ps.Duration, http.StatusBadRequest)
			return
		}
		configStages = append(configStages, config.Stage{
			Duration: dur,
			Target:   ps.Target,
			RPS:      ps.RPS,
		})
		totalDuration += dur
	}

	cfg, assertions, err := serviceConfig(svc)
	if err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}
	cfg.Concurrency = 0 // stages control concurrency
	cfg.Duration = totalDuration
	cfg.Stages = configStages
	cfg.OpenModel = body.OpenModel

	patternLabel := body.PatternName
	if patternLabel == "" {
		patternLabel = "custom"
	}
	stagesJSON, _ := json.Marshal(stages)
	_, err = s.launchRun(runSpec{
		id: id, svc: svc, cfg: cfg, assertions: assertions, duration: totalDuration,
		runCfg: RunConfigData{
			Type:        "pattern",
			PatternName: patternLabel,
			Duration:    totalDuration.String(),
			Stages:      string(stagesJSON),
			OpenModel:   body.OpenModel,
		},
	})
	if err != nil {
		runError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]string{"status": "started", "pattern": patternLabel})
}

// ---------- Queue ----------

func (s *Server) handleQueue(w http.ResponseWriter, r *http.Request) {
	switch r.Method {
	case http.MethodGet:
		s.getQueue(w, r)
	case http.MethodPost:
		s.addToQueue(w, r)
	default:
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
	}
}

func (s *Server) handleQueueRoute(w http.ResponseWriter, r *http.Request) {
	path := strings.TrimPrefix(r.URL.Path, "/api/queue/")
	if path == "add" && r.Method == http.MethodPost {
		s.addToQueue(w, r)
		return
	}
	if path == "clear" && r.Method == http.MethodPost {
		s.clearQueue(w, r)
		return
	}
	if path == "reorder" && r.Method == http.MethodPost {
		s.reorderQueue(w, r)
		return
	}
	// DELETE /api/queue/{id} — remove by stable item id (not position).
	if r.Method == http.MethodDelete {
		id, err := strconv.ParseInt(path, 10, 64)
		if err != nil {
			http.Error(w, "invalid queue id", http.StatusBadRequest)
			return
		}
		s.removeFromQueue(w, r, id)
		return
	}
	http.NotFound(w, r)
}

// startQueueProcessor launches the queue worker if it isn't already running.
func (s *Server) startQueueProcessor() {
	s.queueMu.Lock()
	if !s.queueRunning {
		s.queueRunning = true
		go s.processQueue()
	}
	s.queueMu.Unlock()
}

func (s *Server) addToQueue(w http.ResponseWriter, r *http.Request) {
	var body struct {
		ServiceID int64 `json:"service_id"`
	}
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
		http.Error(w, "invalid json: "+err.Error(), http.StatusBadRequest)
		return
	}

	// Verify the service exists.
	svc, err := s.store.GetService(body.ServiceID)
	if err != nil || svc == nil {
		http.Error(w, "service not found", http.StatusNotFound)
		return
	}

	// Prevent silent duplicate enqueues of the same service.
	if n, _ := s.store.CountQueueForService(body.ServiceID); n > 0 {
		writeJSON(w, http.StatusConflict, map[string]string{"error": "Service is already in the queue."})
		return
	}

	id, err := s.store.EnqueueTest(body.ServiceID)
	if err != nil {
		dbError(w, err)
		return
	}
	s.startQueueProcessor()
	writeJSON(w, http.StatusOK, map[string]int64{"id": id})
}

func (s *Server) getQueue(w http.ResponseWriter, _ *http.Request) {
	items, err := s.store.ListQueue()
	if err != nil {
		dbError(w, err)
		return
	}

	s.queueMu.Lock()
	running := s.queueRunning
	s.queueMu.Unlock()

	// Collect every in-flight test (manual concurrent runs and any queue run),
	// not just one, so the UI can list them all. Snapshot ids under the lock,
	// then resolve names without holding it (GetService hits the DB).
	s.mu.RLock()
	type runInfo struct {
		id   int64
		kind string
	}
	infos := make([]runInfo, 0, len(s.runs))
	for id, rs := range s.runs {
		infos = append(infos, runInfo{id: id, kind: rs.kind})
	}
	s.mu.RUnlock()
	sort.Slice(infos, func(i, j int) bool { return infos[i].id < infos[j].id })
	runningCount := len(infos)

	runningTests := make([]map[string]interface{}, 0, len(infos))
	var currentEntry *queueEntry
	for _, in := range infos {
		svc, _ := s.store.GetService(in.id)
		name := fmt.Sprintf("Service #%d", in.id)
		if svc != nil {
			name = svc.Name
		}
		runningTests = append(runningTests, map[string]interface{}{
			"service_id": in.id,
			"name":       name,
			"kind":       in.kind,
		})
		if currentEntry == nil {
			currentEntry = &queueEntry{ServiceID: in.id, Name: name}
		}
	}

	pending := make([]queueEntry, 0, len(items))
	for _, it := range items {
		svc, _ := s.store.GetService(it.ServiceID)
		name := fmt.Sprintf("Service #%d", it.ServiceID)
		if svc != nil {
			name = svc.Name
		}
		pending = append(pending, queueEntry{ID: it.ID, ServiceID: it.ServiceID, Name: name})
	}

	writeJSON(w, http.StatusOK, map[string]interface{}{
		"items":         pending,
		"current":       currentEntry,
		"running_tests": runningTests,
		"running":       running || runningCount > 0,
	})
}

func (s *Server) clearQueue(w http.ResponseWriter, _ *http.Request) {
	if err := s.store.ClearQueue(); err != nil {
		dbError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]string{"status": "cleared"})
}

func (s *Server) removeFromQueue(w http.ResponseWriter, _ *http.Request, id int64) {
	if err := s.store.RemoveQueueItem(id); err != nil {
		http.Error(w, "not found", http.StatusNotFound)
		return
	}
	writeJSON(w, http.StatusOK, map[string]string{"status": "ok"})
}

func (s *Server) reorderQueue(w http.ResponseWriter, r *http.Request) {
	var body struct {
		IDs []int64 `json:"ids"`
	}
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
		http.Error(w, "invalid json: "+err.Error(), http.StatusBadRequest)
		return
	}
	if err := s.store.ReorderQueue(body.IDs); err != nil {
		dbError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]string{"status": "ok"})
}

func (s *Server) processQueue() {
	for {
		// On shutdown, leave the remaining items persisted for the next start.
		if s.isShuttingDown() {
			s.queueMu.Lock()
			s.queueRunning = false
			s.queueMu.Unlock()
			return
		}
		item, err := s.store.PopQueue()
		if err != nil {
			logger.Error("queue: pop failed", logger.Fields("error", err.Error()))
		}
		if item == nil {
			// Re-check under queueMu before exiting: an item enqueued after the
			// empty pop would otherwise wait until the next enqueue (its
			// startQueueProcessor saw queueRunning=true and did nothing).
			s.queueMu.Lock()
			if items, lerr := s.store.ListQueue(); lerr == nil && len(items) > 0 {
				s.queueMu.Unlock()
				continue
			}
			s.queueRunning = false
			s.queueMu.Unlock()
			return
		}
		s.runQueuedTest(item.ServiceID, "queue")
	}
}

// runQueuedTest runs a service's test synchronously (queue and scheduler).
// A queue item waits for a test already running on the same service; an
// overlapping scheduled run is skipped instead.
func (s *Server) runQueuedTest(serviceID int64, runType ...string) {
	cfgType := "queue"
	if len(runType) > 0 && runType[0] != "" {
		cfgType = runType[0]
	}
	svc, err := s.store.GetService(serviceID)
	if err != nil || svc == nil {
		logger.Warn("queue: service not found, skipping", logger.Fields("service_id", serviceID))
		return
	}
	cfg, assertions, err := serviceConfig(svc)
	if err != nil {
		logger.Error("queue: invalid service config", logger.Fields("service_id", serviceID, "error", err.Error()))
		return
	}
	spec := runSpec{
		id: serviceID, svc: svc, cfg: cfg, assertions: assertions, duration: cfg.Duration,
		runCfg: RunConfigData{
			Type:        cfgType,
			Concurrency: cfg.Concurrency,
			Duration:    svc.Duration,
			RPS:         cfg.RPS,
			ArrivalRate: cfg.ArrivalRate,
			ThinkTimeMs: svc.ThinkTimeMs,
		},
	}
	for {
		done, err := s.launchRun(spec)
		switch {
		case err == nil:
			<-done
			return
		case errors.Is(err, errAlreadyRunning) && cfgType == "queue":
			if !s.waitIdle(serviceID) {
				return
			}
		default:
			logger.Warn("test not started", logger.Fields("service_id", serviceID, "type", cfgType, "error", err.Error()))
			return
		}
	}
}

func (s *Server) handleBulkQueueAdd(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	var body struct {
		ServiceIDs []int64 `json:"service_ids"`
	}
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
		http.Error(w, "invalid json", 400)
		return
	}
	added := 0
	for _, id := range body.ServiceIDs {
		// Skip services that don't exist or are already queued.
		if svc, _ := s.store.GetService(id); svc == nil {
			continue
		}
		if n, _ := s.store.CountQueueForService(id); n > 0 {
			continue
		}
		if _, err := s.store.EnqueueTest(id); err == nil {
			added++
		}
	}
	if added > 0 {
		s.startQueueProcessor()
	}
	items, _ := s.store.ListQueue()
	writeJSON(w, http.StatusOK, map[string]int{"added": added, "queue_length": len(items)})
}

// ResumeQueue restarts the queue processor if there are pending items left
// from a previous run (the queue is persisted across restarts).
func (s *Server) ResumeQueue() {
	items, err := s.store.ListQueue()
	if err != nil {
		logger.Error("queue: failed to load persisted queue", logger.Fields("error", err.Error()))
		return
	}
	if len(items) > 0 {
		logger.Info("queue: resuming persisted queue", logger.Fields("pending", len(items)))
		s.startQueueProcessor()
	}
}
