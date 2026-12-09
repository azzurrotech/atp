package ratelimit

import (
	"testing"
	"time"
)

func TestBurstThenRefill(t *testing.T) {
	var now time.Time = time.Now()
	l := New(10, 2) // 10 tokens/sec, burst 2
	l.now = func() time.Time { return now }

	if !l.Allow("a") || !l.Allow("a") {
		t.Fatal("expected first two requests to pass within burst")
	}
	if l.Allow("a") {
		t.Fatal("third request must be rejected (burst exhausted)")
	}

	// 300ms at 10 rps refills ~3 tokens, capped at burst.
	now = now.Add(300 * time.Millisecond)
	if !l.Allow("a") {
		t.Fatal("expected request to pass after refill")
	}
}

func TestKeysAreIndependent(t *testing.T) {
	var now time.Time = time.Now()
	l := New(1, 1)
	l.now = func() time.Time { return now }

	if !l.Allow("a") || !l.Allow("b") {
		t.Fatal("distinct keys must each get their own bucket")
	}
	if l.Allow("a") {
		t.Fatal("key a exhausted, must stay rejected")
	}
}

func TestNilLimiterAllows(t *testing.T) {
	var l *Limiter
	if !l.Allow("anyone") {
		t.Fatal("nil limiter must allow (disables limiting)")
	}
}
