// Package ratelimit is a small in-memory sliding-window limiter for the
// sign-in and password-reset routes.
package ratelimit

import (
	"sync"
	"time"
)

// maxKeys bounds memory: a new key past it evicts expired keys, then the one
// used longest ago.
const maxKeys = 10_000

type Limiter struct {
	mu     sync.Mutex
	hits   map[string][]time.Time
	max    int
	window time.Duration
	now    func() time.Time
}

// New allows max attempts per key in each window.
func New(max int, window time.Duration) *Limiter {
	return &Limiter{hits: map[string][]time.Time{}, max: max, window: window, now: time.Now}
}

// Take records an attempt and reports whether it is allowed. Recording up
// front means parallel requests cannot all slip under the limit.
func (l *Limiter) Take(key string) bool {
	l.mu.Lock()
	defer l.mu.Unlock()
	now := l.now()
	if _, known := l.hits[key]; !known && len(l.hits) >= maxKeys {
		l.evict(now)
	}
	recent := l.recent(l.hits[key], now)
	if len(recent) >= l.max {
		l.hits[key] = recent
		return false
	}
	l.hits[key] = append(recent, now)
	return true
}

// evict removes expired keys, or failing that the one used longest ago.
func (l *Limiter) evict(now time.Time) {
	var oldest string
	var oldestAt time.Time
	for k, v := range l.hits {
		if len(l.recent(v, now)) == 0 {
			delete(l.hits, k)
		} else if last := v[len(v)-1]; oldestAt.IsZero() || last.Before(oldestAt) {
			oldest, oldestAt = k, last
		}
	}
	if len(l.hits) >= maxKeys {
		delete(l.hits, oldest)
	}
}

// Refund gives back the latest attempt, for one that turned out legitimate.
func (l *Limiter) Refund(key string) {
	l.mu.Lock()
	defer l.mu.Unlock()
	if v := l.hits[key]; len(v) > 0 {
		l.hits[key] = v[:len(v)-1]
	}
}

func (l *Limiter) recent(v []time.Time, now time.Time) []time.Time {
	for len(v) > 0 && now.Sub(v[0]) >= l.window {
		v = v[1:]
	}
	return v
}
