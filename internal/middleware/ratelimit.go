package middleware

import (
	"net/http"
	"strconv"
	"sync"
	"time"
)

type rlBucket struct {
	count   int
	resetAt time.Time
}

// RateLimiter adalah pembatas fixed-window di memori (satu instance server).
// Datanya hilang saat restart; abstraksi cache bersama menyusul di Phase 14.
type RateLimiter struct {
	mu      sync.Mutex
	limit   int
	window  time.Duration
	buckets map[string]*rlBucket
	calls   int
	now     func() time.Time
}

func NewRateLimiter(limit int, window time.Duration) *RateLimiter {
	return &RateLimiter{
		limit:   limit,
		window:  window,
		buckets: make(map[string]*rlBucket),
		now:     time.Now,
	}
}

// Allow mencatat satu hit untuk key. Jika ditolak, kembalian kedua = sisa waktu tunggu.
func (l *RateLimiter) Allow(key string) (bool, time.Duration) {
	l.mu.Lock()
	defer l.mu.Unlock()

	now := l.now()
	l.calls++
	if l.calls%1000 == 0 || len(l.buckets) > 10000 {
		for k, b := range l.buckets {
			if !now.Before(b.resetAt) {
				delete(l.buckets, k)
			}
		}
		if len(l.buckets) > 100000 { // batas keras anti kehabisan memori
			l.buckets = make(map[string]*rlBucket)
		}
	}

	b, ok := l.buckets[key]
	if !ok || !now.Before(b.resetAt) {
		l.buckets[key] = &rlBucket{count: 1, resetAt: now.Add(l.window)}
		return true, 0
	}
	if b.count >= l.limit {
		return false, b.resetAt.Sub(now)
	}
	b.count++
	return true, 0
}

// RateLimit membuat middleware; keyFn menentukan kunci (mis. IP klien).
func RateLimit(l *RateLimiter, keyFn func(*http.Request) string) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			ok, retry := l.Allow(keyFn(r))
			if !ok {
				w.Header().Set("Retry-After", strconv.Itoa(int(retry/time.Second)+1))
				http.Error(w, "Too Many Requests", http.StatusTooManyRequests)
				return
			}
			next.ServeHTTP(w, r)
		})
	}
}
