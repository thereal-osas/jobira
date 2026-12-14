package middleware

import (
	"net"
	"net/http"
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

func (rl *RateLimiter) Middleware(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if isMonitoringProbe(r) {
			next.ServeHTTP(w, r)
			return
		}
		ip := r.RemoteAddr

		if host, _, err := net.SplitHostPort(r.RemoteAddr); err == nil {
			ip = host
		}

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
			response.Error(w, http.StatusTooManyRequests, "too many requests")
			return
		}

		rl.mu.Unlock()
		next.ServeHTTP(w, r)
	})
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
