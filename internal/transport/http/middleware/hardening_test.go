package middleware

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/rodrigueghenda/jobira/internal/transport/http/response"
)

func TestClientIPResolver(t *testing.T) {
	resolve, err := ClientIPResolver([]string{"10.0.0.0/8", "192.0.2.1"}, "")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	tests := []struct {
		name   string
		remote string
		xff    string
		want   string
	}{
		{name: "untrusted remote ignores header", remote: "203.0.113.5:4000", xff: "198.51.100.7", want: "203.0.113.5"},
		{name: "trusted proxy uses client", remote: "10.1.2.3:4000", xff: "198.51.100.7", want: "198.51.100.7"},
		{name: "skips trusted hops from the right", remote: "10.1.2.3:4000", xff: "198.51.100.7, 192.0.2.1, 10.9.9.9", want: "198.51.100.7"},
		{name: "spoofed left entry is not used", remote: "10.1.2.3:4000", xff: "1.1.1.1, 198.51.100.7", want: "198.51.100.7"},
		{name: "no header falls back to remote", remote: "10.1.2.3:4000", want: "10.1.2.3"},
		{name: "garbage header falls back to remote", remote: "10.1.2.3:4000", xff: "not-an-ip", want: "10.1.2.3"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			req := httptest.NewRequest(http.MethodGet, "/", nil)
			req.RemoteAddr = tt.remote
			if tt.xff != "" {
				req.Header.Set("X-Forwarded-For", tt.xff)
			}

			if got := resolve(req); got != tt.want {
				t.Fatalf("expected %s, got %s", tt.want, got)
			}
		})
	}
}

// Railway's X-Forwarded-For ends with its own edge address, so the visitor is
// read from X-Real-IP there.
func TestClientIPResolver_Header(t *testing.T) {
	resolve, err := ClientIPResolver([]string{"100.64.0.0/10"}, "X-Real-IP")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	tests := []struct {
		name   string
		remote string
		real   string
		want   string
	}{
		{name: "trusted proxy", remote: "100.64.0.9:4000", real: "198.51.100.7", want: "198.51.100.7"},
		{name: "untrusted remote ignores header", remote: "203.0.113.5:4000", real: "198.51.100.7", want: "203.0.113.5"},
		{name: "missing header falls back to remote", remote: "100.64.0.9:4000", want: "100.64.0.9"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			req := httptest.NewRequest(http.MethodGet, "/", nil)
			req.RemoteAddr = tt.remote
			req.Header.Set("X-Forwarded-For", "198.51.100.7, 192.0.2.80")
			if tt.real != "" {
				req.Header.Set("X-Real-IP", tt.real)
			}

			if got := resolve(req); got != tt.want {
				t.Fatalf("expected %s, got %s", tt.want, got)
			}
		})
	}
}

func TestClientIPResolver_InvalidEntry(t *testing.T) {
	if _, err := ClientIPResolver([]string{"nope"}, ""); err == nil {
		t.Fatal("expected an error for an invalid proxy")
	}
}

func TestSplitRateLimit(t *testing.T) {
	webhook := NewRateLimiter(1, time.Minute)
	api := NewRateLimiter(1, time.Minute)

	handler := SplitRateLimit(
		func(r *http.Request) bool { return r.URL.Path == "/stripe/webhook" },
		webhook,
		api,
	)(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
	}))

	call := func(path string) int {
		req := httptest.NewRequest(http.MethodPost, path, nil)
		req.RemoteAddr = "192.0.2.50:1234"
		rec := httptest.NewRecorder()
		handler.ServeHTTP(rec, req)
		return rec.Code
	}

	if call("/jobs") != http.StatusOK || call("/stripe/webhook") != http.StatusOK {
		t.Fatal("expected first request on each limiter to pass")
	}

	if call("/jobs") != http.StatusTooManyRequests {
		t.Fatal("expected API limiter to block the second request")
	}

	if call("/stripe/webhook") != http.StatusTooManyRequests {
		t.Fatal("expected webhook limiter to block its own second request")
	}
}

func TestRateLimiter_SetsRetryAfter(t *testing.T) {
	rl := NewRateLimiter(1, time.Minute)
	handler := rl.Middleware(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {}))

	for i := 0; i < 2; i++ {
		req := httptest.NewRequest(http.MethodGet, "/", nil)
		req.RemoteAddr = "192.0.2.60:1"
		rec := httptest.NewRecorder()
		handler.ServeHTTP(rec, req)

		if i == 1 && rec.Header().Get("Retry-After") == "" {
			t.Fatal("expected Retry-After header")
		}
	}
}

func TestHideServerErrors(t *testing.T) {
	handler := HideServerErrors(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/fail":
			response.Error(w, http.StatusInternalServerError, `pq: relation "users" does not exist`)
		case "/bad":
			response.Error(w, http.StatusBadRequest, "invalid input")
		default:
			response.JSON(w, http.StatusOK, map[string]string{"ok": "yes"})
		}
	}))

	serve := func(path string) *httptest.ResponseRecorder {
		req := httptest.NewRequest(http.MethodGet, path, nil)
		req = req.WithContext(context.WithValue(req.Context(), RequestIDKey, "req-123"))
		rec := httptest.NewRecorder()
		handler.ServeHTTP(rec, req)
		return rec
	}

	failed := serve("/fail")
	if failed.Code != http.StatusInternalServerError {
		t.Fatalf("expected 500, got %d", failed.Code)
	}

	if strings.Contains(failed.Body.String(), "pq:") {
		t.Fatalf("internal error leaked: %s", failed.Body.String())
	}

	var body serverErrorBody
	if err := json.Unmarshal(failed.Body.Bytes(), &body); err != nil {
		t.Fatalf("expected JSON body: %v", err)
	}

	if body.Error != GenericServerErrorMessage || body.RequestID != "req-123" {
		t.Fatalf("unexpected body: %+v", body)
	}

	if bad := serve("/bad"); bad.Code != http.StatusBadRequest || !strings.Contains(bad.Body.String(), "invalid input") {
		t.Fatalf("4xx should pass through unchanged, got %d %s", bad.Code, bad.Body.String())
	}

	if ok := serve("/ok"); ok.Code != http.StatusOK || !strings.Contains(ok.Body.String(), `"ok":"yes"`) {
		t.Fatalf("2xx should pass through unchanged, got %d %s", ok.Code, ok.Body.String())
	}
}

func TestHideServerErrors_CatchesRecoveredPanics(t *testing.T) {
	handler := HideServerErrors(Recover(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		panic("boom")
	})))

	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/", nil))

	if rec.Code != http.StatusInternalServerError || !strings.Contains(rec.Body.String(), GenericServerErrorMessage) {
		t.Fatalf("unexpected response %d %s", rec.Code, rec.Body.String())
	}
}
