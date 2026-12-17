package app

import (
	"fmt"
	"net/http"
	"net/http/httptest"
	"regexp"
	"strings"
	"testing"

	"github.com/go-chi/chi/v5"
)

// publicRoutes is everything that works without signing in. Adding a route
// here makes it public on purpose; any other route must refuse visitors.
var publicRoutes = map[string]bool{
	"GET /":       true,
	"GET /health": true,
	"GET /ready":  true,
	"GET /launch": true,

	"POST /auth/register": true,
	"POST /auth/login":    true,

	"POST /waitlist/":      true,
	"GET /waitlist/{code}": true,

	"GET /jobs/":                                            true,
	"GET /jobs/search":                                      true,
	"GET /jobs/{id}":                                        true,
	"GET /available-now/cleaners":                           true,
	"GET /availability/cleaners/{cleanerID}":                true,
	"GET /availability/cleaners/{cleanerID}/calendar":       true,
	"GET /availability/cleaners/{cleanerID}/next-available": true,
	"GET /profile-media/users/{userID}":                     true,
	"GET /profile-media/companies/{companyID}":              true,
	"GET /reputation/{cleanerID}":                           true,
	"GET /reviews/cleaners/{cleanerID}":                     true,
	"GET /work-proof/cleaners/{cleanerID}":                  true,
	"GET /subscriptions/plans":                              true,
	"GET /payg/fee":                                         true,

	// Checked by Stripe's signature instead of a sign-in.
	"POST /stripe/webhook": true,
}

var routeParam = regexp.MustCompile(`\{[^}]+\}`)

func TestEveryRouteNeedsSignInUnlessListed(t *testing.T) {
	application := newTestApp(t)
	seen := map[string]bool{}
	// Each request comes from a new address so the rate limit stays out of it.
	client := 0

	err := chi.Walk(application.R, func(method, route string, _ http.Handler, _ ...func(http.Handler) http.Handler) error {
		name := method + " " + strings.ReplaceAll(route, "/*/", "/")
		seen[name] = true

		if publicRoutes[name] {
			return nil
		}

		client++
		req := httptest.NewRequest(method, routeParam.ReplaceAllString(strings.TrimPrefix(name, method+" "), "1"), nil)
		req.RemoteAddr = fmt.Sprintf("10.0.%d.1:1", client%250)
		rec := httptest.NewRecorder()
		application.R.ServeHTTP(rec, req)

		if rec.Code != http.StatusUnauthorized {
			t.Errorf("%s answered %d to a visitor, want 401", name, rec.Code)
		}

		return nil
	})
	if err != nil {
		t.Fatal(err)
	}

	for name := range publicRoutes {
		if !seen[name] {
			t.Errorf("%s is listed as public but doesn't exist", name)
		}
	}

	t.Logf("%d routes, %d need signing in", len(seen), client)
}

func TestResponsesCarrySecurityHeaders(t *testing.T) {
	rec := httptest.NewRecorder()
	newTestApp(t).R.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/health", nil))

	for name, want := range map[string]string{
		"Strict-Transport-Security": "max-age=31536000; includeSubDomains",
		"X-Content-Type-Options":    "nosniff",
		"X-Frame-Options":           "DENY",
		"Cache-Control":             "no-store",
	} {
		if got := rec.Header().Get(name); got != want {
			t.Errorf("%s = %q, want %q", name, got, want)
		}
	}
}

func TestSignInHasItsOwnSmallerAllowance(t *testing.T) {
	router := newTestApp(t).R
	send := func(method, path string) int {
		rec := httptest.NewRecorder()
		router.ServeHTTP(rec, httptest.NewRequest(method, path, strings.NewReader("{}")))
		return rec.Code
	}

	for i := 0; i < 20; i++ {
		if code := send(http.MethodPost, "/auth/login"); code == http.StatusTooManyRequests {
			t.Fatalf("stopped too early, at request %d", i+1)
		}
	}

	if code := send(http.MethodPost, "/auth/login"); code != http.StatusTooManyRequests {
		t.Fatalf("got %d, want 429", code)
	}
	if code := send(http.MethodGet, "/launch"); code != http.StatusOK {
		t.Fatalf("browsing should still work, got %d", code)
	}
}

func TestHugeRequestIsRefused(t *testing.T) {
	body := "{\"full_name\":\"" + strings.Repeat("a", 2<<20) + "\"}"
	rec := httptest.NewRecorder()
	newTestApp(t).R.ServeHTTP(rec, httptest.NewRequest(http.MethodPost, "/auth/register", strings.NewReader(body)))

	if rec.Code != http.StatusBadRequest {
		t.Fatalf("got %d, want 400", rec.Code)
	}
}
