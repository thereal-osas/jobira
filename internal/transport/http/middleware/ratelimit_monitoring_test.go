package middleware

import (
	"net/http"
	"net/http/httptest"
	"sync"
	"testing"
	"time"
)

func TestRateLimiterMonitoringIsolation(t *testing.T) {
	cases := []struct {
		name   string
		method string
		path   string
		exempt bool
	}{
		{"health_get", "GET", "/health", true},
		{"ready_get", "GET", "/ready", true},
		{"health_post", "POST", "/health", false},
		{"ready_post", "POST", "/ready", false},
		{"health_head", "HEAD", "/health", false},
		{"ready_delete", "DELETE", "/ready", false},
		{"health_child", "GET", "/health/private", false},
		{"ready_child", "GET", "/ready/private", false},
		{"encoded_path", "GET", "/%72eady", false},
		{"commercial_route", "GET", "/jobs", false},
		{"authentication_route", "POST", "/auth/login", false},
		{"trailing_slash", "GET", "/ready/", false},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			rl := &RateLimiter{
				visitors: make(map[string]*visitor),
				limit:    1,
				window:   time.Minute,
			}

			handler := rl.Middleware(http.HandlerFunc(
				func(w http.ResponseWriter, r *http.Request) {
					w.WriteHeader(http.StatusOK)
				},
			))

			for i := 0; i < 3; i++ {
				req := httptest.NewRequest(tc.method, tc.path, nil)
				req.RemoteAddr = "192.0.2.10:12345"
				rec := httptest.NewRecorder()

				handler.ServeHTTP(rec, req)

				expected := http.StatusOK

				if !tc.exempt && i > 0 {
					expected = http.StatusTooManyRequests
				}

				if rec.Code != expected {
					t.Fatalf(
						"request %d: got %d want %d",
						i, rec.Code, expected,
					)
				}
			}

			if tc.exempt && len(rl.visitors) != 0 {
				t.Fatal("monitoring consumed commercial quota")
			}
		})
	}
}

func TestRateLimiterMonitoringConcurrentCapacity(t *testing.T) {
	rl := &RateLimiter{
		visitors: make(map[string]*visitor),
		limit:    100,
		window:   time.Minute,
	}

	handler := rl.Middleware(http.HandlerFunc(
		func(w http.ResponseWriter, r *http.Request) {
			w.WriteHeader(http.StatusOK)
		},
	))

	var wg sync.WaitGroup
	results := make(chan int, 2000)

	for worker := 0; worker < 20; worker++ {
		wg.Add(1)

		go func() {
			defer wg.Done()

			for i := 0; i < 100; i++ {
				req := httptest.NewRequest(
					http.MethodGet, "/ready", nil,
				)
				req.RemoteAddr = "192.0.2.10:12345"

				rec := httptest.NewRecorder()
				handler.ServeHTTP(rec, req)

				results <- rec.Code
			}
		}()
	}

	wg.Wait()
	close(results)

	count := 0

	for status := range results {
		if status != http.StatusOK {
			t.Fatalf("monitoring rejected: %d", status)
		}
		count++
	}

	if count != 2000 || len(rl.visitors) != 0 {
		t.Fatal("monitoring isolation failed")
	}

	for i := 0; i < 101; i++ {
		req := httptest.NewRequest(
			http.MethodGet, "/jobs", nil,
		)
		req.RemoteAddr = "192.0.2.10:12345"

		rec := httptest.NewRecorder()
		handler.ServeHTTP(rec, req)

		expected := http.StatusOK

		if i == 100 {
			expected = http.StatusTooManyRequests
		}

		if rec.Code != expected {
			t.Fatalf(
				"commercial request %d: got %d want %d",
				i, rec.Code, expected,
			)
		}
	}

	req := httptest.NewRequest(
		http.MethodGet, "/ready", nil,
	)
	req.RemoteAddr = "192.0.2.10:12345"

	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatal("commercial traffic blocked monitoring")
	}
}
