package server

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"time"

	"github.com/mertgundoganx/gload/v2/internal/logger"
	"github.com/mertgundoganx/gload/v2/internal/prom"
	"github.com/mertgundoganx/gload/v2/internal/runner"
	"github.com/mertgundoganx/gload/v2/internal/storage"
	"github.com/mertgundoganx/gload/v2/pkg/config"
)

var (
	errAlreadyRunning = errors.New("test already running")
	errShuttingDown   = errors.New("server is shutting down")
	errServiceGone    = errors.New("service not found")
)

// serviceConfig builds the full runner configuration for a stored service:
// its request shape (see capacityConfigForService) plus the load settings.
// Every way of running a service (manual, queue, schedule, profile, pattern,
// distributed) starts from this, so they all honour the same options.
func serviceConfig(svc *storage.Service) (*config.Config, []config.Assertion, error) {
	cfg := capacityConfigForService(svc)
	dur, err := time.ParseDuration(svc.Duration)
	if err != nil {
		return nil, nil, fmt.Errorf("invalid duration: %w", err)
	}
	cfg.Concurrency = svc.Concurrency
	cfg.Duration = dur
	cfg.WarmupDuration = time.Duration(svc.WarmupSeconds) * time.Second
	cfg.ThinkTime = time.Duration(svc.ThinkTimeMs) * time.Millisecond
	cfg.ThinkTimeMax = time.Duration(svc.ThinkTimeMaxMs) * time.Millisecond
	cfg.ArrivalRate = svc.ArrivalRate
	cfg.WarmupConns = svc.WarmupConns
	cfg.AdaptiveConcurrency = svc.AdaptiveConcurrency != 0
	cfg.AdaptiveTargetMs = svc.AdaptiveTargetMs
	cfg.RequestsPerIteration = svc.RequestsPerIteration
	if cfg.RequestsPerIteration <= 0 {
		cfg.RequestsPerIteration = 1
	}
	cfg.CircuitBreaker = svc.CircuitBreaker != 0

	var assertions []config.Assertion
	if svc.Assertions != "" && svc.Assertions != "[]" {
		_ = json.Unmarshal([]byte(svc.Assertions), &assertions)
	}
	return cfg, assertions, nil
}

// runSpec describes one test run of a service.
type runSpec struct {
	id         int64
	svc        *storage.Service
	cfg        *config.Config
	assertions []config.Assertion
	duration   time.Duration // nominal, for the live progress bar
	runCfg     RunConfigData // recorded with the result
}

// canStartLocked reports why service id cannot start a run, or nil. Callers
// hold s.mu, which deletes also hold: so a service cannot be deleted between
// this check and the run's registration, nor a run start on a service that
// was just deleted.
func (s *Server) canStartLocked(id int64) error {
	switch {
	case s.shuttingDown:
		return errShuttingDown
	case s.runs[id] != nil:
		return errAlreadyRunning
	case !s.store.ServiceExists(id):
		return errServiceGone
	}
	return nil
}

// launchRun validates the configuration, registers the run (a service runs at
// most one test at a time) and executes it in the background: the result is
// saved, metrics/notifications/broadcasts are sent, and the returned channel
// is closed once all of that is done.
func (s *Server) launchRun(spec runSpec) (<-chan struct{}, error) {
	if err := spec.cfg.Validate(); err != nil {
		return nil, err
	}
	rn := runner.New(spec.cfg)
	if err := rn.InitErr(); err != nil {
		rn.Close()
		return nil, err
	}

	s.mu.Lock()
	if err := s.canStartLocked(spec.id); err != nil {
		s.mu.Unlock()
		rn.Close()
		return nil, err
	}
	ctx, cancel := context.WithCancel(context.Background())
	rs := &runState{runner: rn, cancel: cancel, duration: spec.duration}
	s.runs[spec.id] = rs
	prom.Global.SetRunning(len(s.runs))
	s.runWG.Add(1)
	s.mu.Unlock()

	id, svc := spec.id, spec.svc
	go s.broadcast.send("test_started", map[string]interface{}{"service_id": id, "service_name": svc.Name})

	done := make(chan struct{})
	go func() {
		defer s.runWG.Done()
		defer close(done)

		rn.Run(ctx)
		cancel()
		rn.Close() // release keep-alive sockets and protocol plugin resources
		snap := rn.Metrics.Snapshot()

		tr := snapshotToTestResult(snap)
		if len(spec.assertions) > 0 {
			tr.Status, tr.AssertionResults = evaluateAssertions(snap, spec.assertions)
		}
		runCfgJSON, _ := json.Marshal(spec.runCfg)
		tr.RunConfig = string(runCfgJSON)

		if err := s.store.SaveTestResult(id, &tr); err != nil {
			logger.Error("failed to save test result", logger.Fields("service_id", id, "type", spec.runCfg.Type, "error", err.Error()))
		}

		errRate := 0.0
		if tr.TotalReqs > 0 {
			errRate = float64(tr.Errors) / float64(tr.TotalReqs) * 100
		}
		prom.Global.RecordTestComplete(tr.Status != "fail", tr.TotalReqs, tr.Errors, tr.RPS, tr.AvgLatencyMs, tr.P95LatencyMs, errRate)

		go s.sendNotification(svc.Name, svc.URL, &tr)
		go s.broadcast.send("test_completed", map[string]interface{}{
			"service_id": id, "service_name": svc.Name, "status": tr.Status,
			"rps": tr.RPS, "avg_latency_ms": tr.AvgLatencyMs,
		})

		// The result is saved before the run is unregistered, so a live
		// stream that sees "not running" finds the final result.
		s.mu.Lock()
		if s.runs[id] == rs {
			delete(s.runs, id)
		}
		prom.Global.SetRunning(len(s.runs))
		s.mu.Unlock()
	}()
	return done, nil
}

// waitIdle blocks until the service has no running test. It returns false if
// a shutdown begins first.
func (s *Server) waitIdle(id int64) bool {
	for {
		s.mu.RLock()
		_, running := s.runs[id]
		shutting := s.shuttingDown
		s.mu.RUnlock()
		if shutting {
			return false
		}
		if !running {
			return true
		}
		time.Sleep(500 * time.Millisecond)
	}
}
