package httpapi

import (
	"net/http"
	"sync"
	"time"

	"golang.org/x/time/rate"
)

// rateLimiter is a token bucket per key. It lives in memory, which is right
// for one instance; several instances would need a shared store such as Redis.
type rateLimiter struct {
	mu        sync.Mutex
	buckets   map[string]*bucket
	perMinute int
	now       func() time.Time
	lastSweep time.Time
}

type bucket struct {
	limiter *rate.Limiter
	seen    time.Time
}

const bucketIdle = 10 * time.Minute

func newRateLimiter(perMinute int, now func() time.Time) *rateLimiter {
	if now == nil {
		now = time.Now
	}
	return &rateLimiter{buckets: map[string]*bucket{}, perMinute: perMinute, now: now}
}

func (l *rateLimiter) allow(key string) bool {
	l.mu.Lock()
	defer l.mu.Unlock()
	now := l.now()

	// Forget idle keys so the map cannot grow without bound.
	if now.Sub(l.lastSweep) > bucketIdle {
		for k, b := range l.buckets {
			if now.Sub(b.seen) > bucketIdle {
				delete(l.buckets, k)
			}
		}
		l.lastSweep = now
	}

	b, ok := l.buckets[key]
	if !ok {
		every := rate.Every(time.Minute / time.Duration(l.perMinute))
		b = &bucket{limiter: rate.NewLimiter(every, l.perMinute)}
		l.buckets[key] = b
	}
	b.seen = now
	return b.limiter.AllowN(now, 1)
}

// SEC: rate-limit
func (s *Server) checkRate(key string) error {
	if s.limiter.allow(key) {
		return nil
	}
	err := newError(http.StatusTooManyRequests, "rate_limited", "Too many requests. Slow down and try again.")
	err.RetryAfter = time.Minute / time.Duration(s.limiter.perMinute)
	return err
}

// Each route has its own bucket, so busy refreshes do not block a login.
func (s *Server) limitIP(next handlerFunc) handlerFunc {
	return func(w http.ResponseWriter, r *http.Request) error {
		if err := s.checkRate("ip|" + r.Pattern + "|" + clientIP(r)); err != nil {
			return err
		}
		return next(w, r)
	}
}

func (s *Server) limitUser(next handlerFunc) handlerFunc {
	return func(w http.ResponseWriter, r *http.Request) error {
		if err := s.checkRate("user|" + r.Pattern + "|" + identity(r).UserID.String()); err != nil {
			return err
		}
		return next(w, r)
	}
}
