package middleware

import (
	"net"
	"net/http"
	"strconv"
	"sync"
	"time"

	"github.com/rodrigueghenda/jobira/internal/transport/http/response"
)

type visitor struct {
	request   int
	lastSeen  time.Time
	resetTime time.Time
}

type RateLimiter struct {
	mu       sync.Mutex
	visitors map[string]*visitor
	limit    int
	window   time.Duration

	// keyFunc identifies the client. Nil means the remote IP.
	keyFunc func(*http.Request) string
}

func NewRateLimiter(limit int, window time.Duration) *RateLimiter {
	rl := &RateLimiter{
		visitors: make(map[string]*visitor),
		limit:    limit,
		window:   window,
	}

	go rl.cleanup()

	return rl
}

// NewRateLimiterWithKey is NewRateLimiter with a custom client key, such as
// ClientIPResolver for deployments behind a proxy.
func NewRateLimiterWithKey(limit int, window time.Duration, keyFunc func(*http.Request) string) *RateLimiter {
	rl := NewRateLimiter(limit, window)
	rl.keyFunc = keyFunc

	return rl
}

func (rl *RateLimiter) key(r *http.Request) string {
	if rl.keyFunc != nil {
		return rl.keyFunc(r)
	}

	return remoteIP(r)
}

func remoteIP(r *http.Request) string {
	if host, _, err := net.SplitHostPort(r.RemoteAddr); err == nil {
		return host
	}

	return r.RemoteAddr
}

func (rl *RateLimiter) Middleware(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if isMonitoringProbe(r) {
			next.ServeHTTP(w, r)
			return
		}
		ip := rl.key(r)

		rl.mu.Lock()

		v, exists := rl.visitors[ip]
		now := time.Now()

		if !exists || now.After(v.resetTime) {
			rl.visitors[ip] = &visitor{
				request:   1,
				lastSeen:  now,
				resetTime: now.Add(rl.window),
			}

			rl.mu.Unlock()
			next.ServeHTTP(w, r)
			return
		}

		v.request++
		v.lastSeen = now

		if v.request > rl.limit {
			rl.mu.Unlock()
			w.Header().Set("Retry-After", retryAfterSeconds(v.resetTime.Sub(now)))
			response.Error(w, http.StatusTooManyRequests, "too many requests")
			return
		}

		rl.mu.Unlock()
		next.ServeHTTP(w, r)
	})
}

func retryAfterSeconds(wait time.Duration) string {
	seconds := int(wait.Seconds()) + 1
	if seconds < 1 {
		seconds = 1
	}

	return strconv.Itoa(seconds)
}

// SplitRateLimit sends requests that match to their own limiter, so for
// example Stripe webhook retries never use up a user's allowance.
func SplitRateLimit(match func(*http.Request) bool, matched *RateLimiter, rest *RateLimiter) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		matchedHandler := matched.Middleware(next)
		restHandler := rest.Middleware(next)

		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if match(r) {
				matchedHandler.ServeHTTP(w, r)
				return
			}

			restHandler.ServeHTTP(w, r)
		})
	}
}

// RateLimitOnly applies a limiter to the requests that match and lets the rest
// through.
func RateLimitOnly(match func(*http.Request) bool, limiter *RateLimiter) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		limited := limiter.Middleware(next)

		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if match(r) {
				limited.ServeHTTP(w, r)
				return
			}

			next.ServeHTTP(w, r)
		})
	}
}

func (rl *RateLimiter) cleanup() {
	for {
		time.Sleep(time.Minute)

		rl.mu.Lock()

		for ip, v := range rl.visitors {
			if time.Since(v.lastSeen) > rl.window {
				delete(rl.visitors, ip)
			}
		}

		rl.mu.Unlock()
	}
}

func isMonitoringProbe(r *http.Request) bool {
	return r.Method == http.MethodGet &&
		(r.URL.Path == "/health" ||
			r.URL.Path == "/ready") &&
		r.URL.EscapedPath() == r.URL.Path
}
