// Package ratelimit implements a small per-key token-bucket limiter
// using only the standard library.
package ratelimit

import (
	"sync"
	"time"
)

const maxTrackedKeys = 4096

// Limiter is a concurrency-safe token bucket keyed by an arbitrary string
// (atp uses the client IP). Buckets idle for more than a minute are evicted
// once the tracked-key map grows, which bounds memory use.
type Limiter struct {
	mu     sync.Mutex
	rps    float64
	burst  int
	limits map[string]*bucket
	now    func() time.Time
}

type bucket struct {
	tokens float64
	last   time.Time
}

// New creates a limiter allowing rps sustained requests with an initial
// burst capacity. Burst is clamped to at least 1.
func New(rps float64, burst int) *Limiter {
	if burst < 1 {
		burst = 1
	}
	return &Limiter{rps: rps, burst: burst, limits: make(map[string]*bucket), now: time.Now}
}

// Allow reports whether the key may proceed right now.
func (l *Limiter) Allow(key string) bool {
	if l == nil || l.rps <= 0 {
		return true
	}
	now := l.now()
	l.mu.Lock()
	defer l.mu.Unlock()

	if len(l.limits) > maxTrackedKeys {
		l.evictStale(now)
	}

	b, ok := l.limits[key]
	if !ok {
		b = &bucket{tokens: float64(l.burst), last: now}
		l.limits[key] = b
	}
	elapsed := now.Sub(b.last).Seconds()
	if elapsed > 0 {
		b.tokens += elapsed * l.rps
		if b.tokens > float64(l.burst) {
			b.tokens = float64(l.burst)
		}
	}
	b.last = now
	if b.tokens >= 1 {
		b.tokens--
		return true
	}
	return false
}

func (l *Limiter) evictStale(now time.Time) {
	for k, b := range l.limits {
		if now.Sub(b.last) > time.Minute {
			delete(l.limits, k)
		}
	}
}
