package metrics

import (
	"testing"
	"time"
)

func TestRecordDroppedHasNoLatency(t *testing.T) {
	m := New()
	for i := 0; i < 40; i++ {
		m.Record(200, 100*time.Millisecond, false)
	}
	for i := 0; i < 60; i++ {
		m.RecordDropped()
	}
	s := m.Snapshot()
	if s.TotalReqs != 100 || s.Errors != 60 || s.DroppedReqs != 60 {
		t.Fatalf("total=%d errors=%d dropped=%d, want 100/60/60", s.TotalReqs, s.Errors, s.DroppedReqs)
	}
	// Drops must not drag the latency distribution towards zero.
	if s.P50Latency != 100*time.Millisecond || s.MinLatency != 100*time.Millisecond {
		t.Errorf("p50=%v min=%v, want 100ms (drops carry no latency)", s.P50Latency, s.MinLatency)
	}
}

func TestStopFreezesSnapshot(t *testing.T) {
	m := New()
	m.Record(200, time.Millisecond, false)
	m.Stop()
	first := m.Snapshot()
	time.Sleep(50 * time.Millisecond)
	second := m.Snapshot()
	if first.Duration != second.Duration || first.RPS != second.RPS {
		t.Errorf("snapshot changed after Stop: %v/%v -> %v/%v", first.Duration, first.RPS, second.Duration, second.RPS)
	}
}

func TestRPSExcludesWarmup(t *testing.T) {
	m := New()
	m.SetWarmup(200 * time.Millisecond)
	time.Sleep(210 * time.Millisecond)
	for i := 0; i < 100; i++ {
		m.Record(200, time.Millisecond, false)
	}
	time.Sleep(100 * time.Millisecond)
	m.Stop()
	s := m.Snapshot()
	// ~100 requests over the ~100ms measured window: ~1000 rps. Counting
	// the warm-up in the denominator would give ~330.
	if s.RPS < 600 {
		t.Errorf("RPS = %.0f, want ~1000 (warm-up excluded from the window)", s.RPS)
	}
}

func TestPercentileIsBucketMean(t *testing.T) {
	h := newLatencyHistogram()
	// Two samples in the same 1ms-wide bucket (>1s): the percentile should be
	// their mean, not the bucket's lower bound.
	h.record(1500*time.Millisecond + 200*time.Microsecond)
	h.record(1500*time.Millisecond + 800*time.Microsecond)
	if got, want := h.percentile(50), 1500*time.Millisecond+500*time.Microsecond; got != want {
		t.Errorf("p50 = %v, want %v", got, want)
	}
}

func TestLatencyWindowIsRecent(t *testing.T) {
	m := New()
	for i := 0; i < 1000; i++ {
		m.Record(200, 10*time.Millisecond, false)
	}
	w := m.NewLatencyWindow()
	for i := 0; i < 10; i++ {
		m.Record(200, 500*time.Millisecond, false)
	}
	p95, n := w.Percentile(95)
	if n != 10 || p95 != 500*time.Millisecond {
		t.Errorf("window p95=%v n=%d, want 500ms over 10 samples", p95, n)
	}
	if _, n := w.Percentile(95); n != 0 {
		t.Errorf("empty window reported %d samples", n)
	}
}

func TestRateLimitPerSecondFromTimeline(t *testing.T) {
	tl := []TimelinePoint{
		{Timestamp: 500 * time.Millisecond, TotalReqs: 50},
		{Timestamp: time.Second, TotalReqs: 100},
		{Timestamp: 1500 * time.Millisecond, TotalReqs: 180},
		{Timestamp: 2 * time.Second, TotalReqs: 250},
	}
	got := perSecondTotals(tl, 1)
	if got[0] != 100 || got[1] != 150 {
		t.Errorf("per-second totals = %v, want map[0:100 1:150]", got)
	}
}
