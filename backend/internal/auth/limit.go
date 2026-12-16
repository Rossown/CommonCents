package auth

import (
	"sync"
	"time"
)

type bucket struct {
	count int
	until time.Time
}

// A bounded, process-local fixed-window limiter. Each authentication attempt
// uses the global, peer and normalized identifier buckets.
type limiter struct {
	mu      sync.Mutex
	buckets map[string]bucket
}

func (l *limiter) allow(now time.Time, peer, identifier string) bool {
	l.mu.Lock()
	defer l.mu.Unlock()
	if l.buckets == nil {
		l.buckets = make(map[string]bucket)
	}
	for k, b := range l.buckets {
		if !now.Before(b.until) {
			delete(l.buckets, k)
		}
	}
	keys := []string{"global", "peer:" + peer, "identifier:" + identifier}
	limits := []int{60, 30, 10}
	for i, k := range keys {
		if l.buckets[k].count >= limits[i] {
			return false
		}
	}
	for _, k := range keys {
		b := l.buckets[k]
		if b.until.IsZero() {
			b.until = now.Add(time.Minute)
		}
		b.count++
		l.buckets[k] = b
	}
	return true
}
