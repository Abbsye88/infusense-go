package handler

import (
	"sync"
	"time"
)

// limiter = pembatas laju sederhana (jendela tetap) di memori. Cukup untuk satu server.
type limiter struct {
	mu      sync.Mutex
	max     int
	window  time.Duration
	hits    map[string]*bucket
	cleaned time.Time
}

type bucket struct {
	n     int
	reset time.Time
}

func newLimiter(max int, window time.Duration) *limiter {
	return &limiter{max: max, window: window, hits: map[string]*bucket{}}
}

// allow: true bila masih di bawah batas. Bila ditolak, retry = sisa detik sampai boleh lagi.
func (l *limiter) allow(key string) (bool, int) {
	now := time.Now()
	l.mu.Lock()
	defer l.mu.Unlock()

	if now.Sub(l.cleaned) > l.window { // buang catatan yang sudah kedaluwarsa
		for k, b := range l.hits {
			if now.After(b.reset) {
				delete(l.hits, k)
			}
		}
		l.cleaned = now
	}
	b, ok := l.hits[key]
	if !ok || now.After(b.reset) {
		b = &bucket{reset: now.Add(l.window)}
		l.hits[key] = b
	}
	if b.n >= l.max {
		return false, int(b.reset.Sub(now).Seconds()) + 1
	}
	b.n++
	return true, 0
}
