package httpapi

import (
	"math"
	"net/http"
	"strconv"
	"sync"
	"time"
)

type rateBucket struct {
	count int
	reset time.Time
}

type rateLimiter struct {
	mu        sync.Mutex
	limit     int
	window    time.Duration
	buckets   map[string]rateBucket
	lastPrune time.Time
}

func newRateLimiter(limit int, window time.Duration) *rateLimiter {
	return &rateLimiter{
		limit:     limit,
		window:    window,
		buckets:   make(map[string]rateBucket),
		lastPrune: time.Now(),
	}
}

func (l *rateLimiter) Allow(key string, now time.Time) (bool, int) {
	l.mu.Lock()
	defer l.mu.Unlock()

	if now.Sub(l.lastPrune) >= l.window || len(l.buckets) > 10000 {
		for k, b := range l.buckets {
			if !b.reset.After(now) {
				delete(l.buckets, k)
			}
		}
		if len(l.buckets) > 10000 {
			for k := range l.buckets {
				delete(l.buckets, k)
				if len(l.buckets) <= 8000 {
					break
				}
			}
		}
		l.lastPrune = now
	}

	b, ok := l.buckets[key]
	if !ok || !b.reset.After(now) {
		l.buckets[key] = rateBucket{count: 1, reset: now.Add(l.window)}
		return true, 0
	}
	if b.count >= l.limit {
		retryAfter := int(math.Ceil(b.reset.Sub(now).Seconds()))
		if retryAfter < 1 {
			retryAfter = 1
		}
		return false, retryAfter
	}
	b.count++
	l.buckets[key] = b
	return true, 0
}

func (a *API) limitUser(rl *rateLimiter, next func(http.ResponseWriter, *http.Request, *caller)) func(http.ResponseWriter, *http.Request, *caller) {
	return func(w http.ResponseWriter, r *http.Request, c *caller) {
		if ok, retryAfter := rl.Allow(c.user.ID, time.Now()); !ok {
			w.Header().Set("Retry-After", strconv.Itoa(retryAfter))
			problem(w, http.StatusTooManyRequests, "rate_limited", "rateLimited", "You're doing that a bit fast. Wait a moment and try again.", nil)
			return
		}
		next(w, r, c)
	}
}
