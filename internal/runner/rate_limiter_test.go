package runner

import (
	"context"
	"testing"
	"time"
)

func TestStartRateLimiterBufferClamp(t *testing.T) {
	// rps <= 0 yields a nil channel and a no-op stop.
	tokens, stop := startRateLimiter(context.Background(), 0)
	if tokens != nil {
		t.Fatal("expected nil tokens channel for rps <= 0")
	}
	stop() // must not panic

	// The buffer holds ~10ms of tokens: it absorbs jitter, not a full second.
	tokens, stop = startRateLimiter(context.Background(), 1000)
	defer stop()
	if got := cap(tokens); got != 10 {
		t.Errorf("buffer cap = %d, want 10", got)
	}

	// A low rate still gets a one-token buffer.
	tokens, stop = startRateLimiter(context.Background(), 5)
	defer stop()
	if got := cap(tokens); got != 1 {
		t.Errorf("buffer cap = %d, want 1", got)
	}

	// An absurd rps is clamped so it can't drive a pathological allocation.
	tokens, stop = startRateLimiter(context.Background(), maxRateLimiterBuffer*500)
	defer stop()
	if got := cap(tokens); got != maxRateLimiterBuffer {
		t.Errorf("buffer cap = %d, want %d (clamped)", got, maxRateLimiterBuffer)
	}
}

func TestRateLimiterNoBurstAfterStall(t *testing.T) {
	// After the consumer stalls for a while, it must not be able to grab more
	// than the small jitter buffer at once (it used to get a full second's
	// worth, i.e. a burst at twice the configured rate).
	tokens, stop := startRateLimiter(context.Background(), 1000)
	defer stop()
	time.Sleep(300 * time.Millisecond)

	got := 0
	deadline := time.After(5 * time.Millisecond)
loop:
	for {
		select {
		case <-tokens:
			got++
		case <-deadline:
			break loop
		}
	}
	if got > 20 {
		t.Errorf("drained %d tokens within 5ms after a stall; want a burst of at most ~10", got)
	}
}
