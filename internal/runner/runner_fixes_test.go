package runner

import (
	"context"
	"net"
	"net/http"
	"net/http/httptest"
	"runtime"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/mertgundoganx/gload/v2/pkg/config"
)

func TestCapacityProbeDoesNotLeakWorkers(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {}))
	defer srv.Close()

	before := runtime.NumGoroutine()
	r := New(&config.Config{URL: srv.URL, Method: "GET", Timeout: 5 * time.Second})
	r.RunCapacityProbe(context.Background(), CapacityConfig{
		Start: 2, Factor: 2, Max: 50, StepRamp: 100 * time.Millisecond, StepHold: 200 * time.Millisecond,
	})
	r.Close()
	srv.CloseClientConnections()

	deadline := time.Now().Add(3 * time.Second)
	for runtime.NumGoroutine() > before+5 && time.Now().Before(deadline) {
		time.Sleep(50 * time.Millisecond)
	}
	if n := runtime.NumGoroutine(); n > before+5 {
		t.Errorf("goroutines: %d before, %d after the probe (workers leaked)", before, n)
	}
}

func TestCircuitBreakerIsOptIn(t *testing.T) {
	var hits atomic.Int64
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		hits.Add(1)
		w.WriteHeader(http.StatusServiceUnavailable)
	}))
	defer srv.Close()

	run := func(cb bool) int64 {
		hits.Store(0)
		r := New(&config.Config{URL: srv.URL, Method: "GET", Concurrency: 2, Duration: 500 * time.Millisecond,
			Timeout: time.Second, CircuitBreaker: cb})
		r.Run(context.Background())
		r.Close()
		return hits.Load()
	}
	off, on := run(false), run(true)
	// With the breaker on, workers pause for 3s after 10 failures, so the
	// target sees only a handful of requests; off, it keeps getting load.
	if off <= on*5 {
		t.Errorf("requests with breaker off=%d, on=%d; expected the default (off) to keep offering load", off, on)
	}
}

func TestCircuitBreakerHalfOpenSingleProbe(t *testing.T) {
	cb := newCircuitBreaker()
	cb.cooldown = 10 * time.Millisecond
	for i := 0; i < int(cb.threshold); i++ {
		cb.recordError()
	}
	if cb.shouldAllow() {
		t.Fatal("breaker should be open right after tripping")
	}
	time.Sleep(15 * time.Millisecond)
	allowed := 0
	for i := 0; i < 50; i++ {
		if cb.shouldAllow() {
			allowed++
		}
	}
	if allowed != 1 {
		t.Errorf("half-open let %d requests through, want exactly 1 probe", allowed)
	}
	cb.recordSuccess()
	if !cb.shouldAllow() || cb.getState() != "closed" {
		t.Error("a successful probe should close the breaker")
	}
}

func TestUnknownProtocolIsAnError(t *testing.T) {
	r := New(&config.Config{URL: "http://127.0.0.1:1", Protocol: "carrier-pigeon", Concurrency: 1,
		Duration: time.Second, Timeout: time.Second})
	if r.InitErr() == nil {
		t.Fatal("expected an error for an unknown protocol")
	}
	r.Run(context.Background()) // must return immediately without sending
	if s := r.Metrics.Snapshot(); s.TotalReqs != 0 {
		t.Errorf("ran %d requests despite the config error", s.TotalReqs)
	}
}

func TestHostPort(t *testing.T) {
	for in, want := range map[string]string{
		"https://api.example.com":   "api.example.com:443",
		"http://api.example.com/x":  "api.example.com:80",
		"grpc://svc.internal:50051": "svc.internal:50051",
		"localhost:9000":            "localhost:9000",
		"ws://[::1]/socket":         "[::1]:80",
	} {
		if got := hostPort(in); got != want {
			t.Errorf("hostPort(%q) = %q, want %q", in, got, want)
		}
	}
}

func TestCoordinatedOmissionCorrection(t *testing.T) {
	r := New(&config.Config{URL: "http://127.0.0.1:1", Concurrency: 1, Duration: time.Second, Timeout: time.Second})
	wc := r.newWorkerCtx(0)
	// Intended interval 100ms, the request took 450ms: the sends that should
	// have gone out at +100, +200, +300ms would have waited 350, 250, 150ms.
	r.correctCoordinatedOmission(wc, 450*time.Millisecond, 100*time.Millisecond)
	s := r.Metrics.Snapshot()
	if s.CorrectedReqs != 3 {
		t.Fatalf("corrected = %d, want 3", s.CorrectedReqs)
	}
	if s.MaxLatency != 350*time.Millisecond || s.MinLatency != 150*time.Millisecond {
		t.Errorf("corrected range = %v..%v, want 150ms..350ms", s.MinLatency, s.MaxLatency)
	}
	// No intended rate (no RPS limit): nothing to correct.
	r2 := New(&config.Config{URL: "http://127.0.0.1:1", Concurrency: 1, Duration: time.Second, Timeout: time.Second})
	r2.correctCoordinatedOmission(wc, time.Second, 0)
	if r2.Metrics.Snapshot().CorrectedReqs != 0 {
		t.Error("corrected without an expected interval")
	}
}

func TestDNSCacheResolverDialsAndCaches(t *testing.T) {
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer ln.Close()
	go func() {
		for {
			c, err := ln.Accept()
			if err != nil {
				return
			}
			c.Close()
		}
	}()
	_, port, _ := net.SplitHostPort(ln.Addr().String())

	r := newDNSCacheResolver(&net.Dialer{Timeout: 2 * time.Second})
	ctx := context.Background()

	// IP literal: no lookup, no cache entry.
	c, err := r.dialContext(ctx, "tcp", net.JoinHostPort("127.0.0.1", port))
	if err != nil {
		t.Fatalf("dial IP literal: %v", err)
	}
	c.Close()

	// Concurrent dials to a name share one lookup and populate the cache.
	var wg sync.WaitGroup
	errs := make(chan error, 20)
	for range 20 {
		wg.Add(1)
		go func() {
			defer wg.Done()
			c, err := r.dialContext(ctx, "tcp", net.JoinHostPort("localhost", port))
			if err != nil {
				errs <- err
				return
			}
			c.Close()
		}()
	}
	wg.Wait()
	close(errs)
	for err := range errs {
		// localhost may resolve to ::1 first where nothing listens; the
		// resolver must fall through to 127.0.0.1.
		t.Errorf("dial localhost: %v", err)
	}
	r.mu.Lock()
	_, cached := r.cache["localhost"]
	inflight := len(r.inflight)
	r.mu.Unlock()
	if !cached || inflight != 0 {
		t.Errorf("cached=%v inflight=%d, want cached and no in-flight lookups", cached, inflight)
	}

	// A cancelled context returns promptly.
	cctx, cancel := context.WithCancel(ctx)
	cancel()
	if _, err := r.dialContext(cctx, "tcp", net.JoinHostPort("gload-test.invalid", port)); err == nil {
		t.Error("dial with cancelled context succeeded")
	}
}
