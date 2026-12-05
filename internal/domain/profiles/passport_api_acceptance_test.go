package profiles

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/go-chi/chi/v5"
	"github.com/rodrigueghenda/jobira/internal/security/identity"
)

func TestPassportFinalHTTPAcceptance(t *testing.T) {
	handler := &PassportHandler{}

	auth := func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(
			w http.ResponseWriter,
			r *http.Request,
		) {
			role := r.Header.Get("X-Acceptance-Role")

			if role != "" {
				r = r.WithContext(identity.WithUser(
					r.Context(),
					identity.UserIdentity{
						UserID: 1,
						Role:   role,
					},
				))
			}

			next.ServeHTTP(w, r)
		})
	}

	adminOnly := func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(
			w http.ResponseWriter,
			r *http.Request,
		) {
			user, err := identity.FromContext(r.Context())

			if err != nil {
				w.WriteHeader(http.StatusUnauthorized)
				return
			}

			if user.Role != "admin" {
				w.WriteHeader(http.StatusForbidden)
				return
			}

			next.ServeHTTP(w, r)
		})
	}

	router := chi.NewRouter()

	RegisterPassportRoutes(router, handler, auth)
	RegisterPassportAdminRoutes(
		router, handler, auth, adminOnly,
	)

	request := func(
		t *testing.T,
		method, path, role, body string,
		expected int,
	) {
		t.Helper()

		req := httptest.NewRequest(
			method, path, strings.NewReader(body),
		)

		req.Header.Set(
			"Content-Type", "application/json",
		)

		if role != "" {
			req.Header.Set(
				"X-Acceptance-Role", role,
			)
		}

		recorder := httptest.NewRecorder()
		router.ServeHTTP(recorder, req)

		if recorder.Code != expected {
			t.Fatalf(
				"Expected HTTP %d, got %d: %s",
				expected,
				recorder.Code,
				recorder.Body.String(),
			)
		}
	}

	t.Run("01_private_read_authentication", func(t *testing.T) {
		for _, path := range []string{
			"/professional-passport/me/earnings",
			"/professional-passport/me/evidence",
			"/professional-passport/me/historical-rewards",
		} {
			request(t, "GET", path, "", "", 401)
		}
	})

	t.Run("02_submission_authentication", func(t *testing.T) {
		for _, path := range []string{
			"/professional-passport/me/experience",
			"/professional-passport/me/references",
			"/professional-passport/me/portfolio/projects",
		} {
			request(t, "POST", path, "", "{}", 401)
		}
	})

	t.Run("03_malformed_json", func(t *testing.T) {
		request(t, "POST",
			"/professional-passport/me/experience",
			"cleaner", "{", 400,
		)
	})

	t.Run("04_unknown_json_fields", func(t *testing.T) {
		request(t, "POST",
			"/professional-passport/me/references",
			"cleaner", `{"unexpected":true}`, 400,
		)
	})

	t.Run("05_multiple_json_objects", func(t *testing.T) {
		request(t, "POST",
			"/professional-passport/me/experience",
			"cleaner", "{} {}", 400,
		)
	})

	t.Run("06_storage_unavailable", func(t *testing.T) {
		request(t, "POST",
			"/professional-passport/me/portfolio/projects/1/upload-ticket",
			"cleaner",
			`{"content_type":"image/jpeg","size_bytes":100}`,
			503,
		)

		request(t, "POST",
			"/professional-passport/me/portfolio/projects/1/finalize",
			"cleaner",
			`{"object_key":"example","ai_usage":"none"}`,
			503,
		)

		request(t, "GET",
			"/professional-passport/portfolio/media/1/download",
			"cleaner", "", 503,
		)
	})

	t.Run("07_invalid_media_identifier", func(t *testing.T) {
		request(t, "GET",
			"/professional-passport/portfolio/media/invalid/download",
			"cleaner", "", 400,
		)
	})

	t.Run("08_admin_boundary", func(t *testing.T) {
		path := "/admin/professional-passport/pending-reviews"

		request(t, "GET", path, "", "", 401)
		request(t, "GET", path, "cleaner", "", 403)

		request(t, "POST",
			"/admin/professional-passport/evidence/experience/1/review",
			"cleaner", "{}", 403,
		)

		request(t, "POST",
			"/admin/professional-passport/portfolio/projects/1/review",
			"cleaner", "{}", 403,
		)
	})

	t.Run("09_admin_request_validation", func(t *testing.T) {
		request(t, "GET",
			"/admin/professional-passport/pending-reviews?limit=invalid",
			"admin", "", 400,
		)

		request(t, "POST",
			"/admin/professional-passport/evidence/invalid/1/review",
			"admin", "{}", 400,
		)
	})

	t.Run("10_earnings_entitlement_policy", func(t *testing.T) {
		cases := map[string]bool{
			"free":     false,
			"standard": true,
			"premium":  true,
			"expired":  false,
			"":         false,
			"unknown":  false,
		}

		for tier, expected := range cases {
			if earningsTierAllowed(tier) != expected {
				t.Fatalf(
					"Incorrect entitlement for %q", tier,
				)
			}
		}

		recorder := httptest.NewRecorder()

		passportError(
			recorder,
			ErrEarningsSubscriptionRequired,
		)

		if recorder.Code != http.StatusForbidden {
			t.Fatal("Subscription error must return HTTP 403")
		}
	})
}
