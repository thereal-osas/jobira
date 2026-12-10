package profilemedia

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/go-chi/chi/v5"
	"github.com/rodrigueghenda/jobira/internal/security/identity"
)

func TestProfileMediaLegacyCreationRoutesDisabled(t *testing.T) {
	r := chi.NewRouter()

	authMiddleware := func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, req *http.Request) {
			ctx := identity.WithUser(
				req.Context(),
				identity.UserIdentity{
					UserID: 42,
					Role:   "cleaner",
				},
			)

			next.ServeHTTP(w, req.WithContext(ctx))
		})
	}

	RegisterRoutes(
		r,
		&Handler{},
		authMiddleware,
	)

	tests := []struct {
		name string
		path string
	}{
		{
			name: "personal media direct creation",
			path: "/profile-media/me",
		},
		{
			name: "company media direct creation",
			path: "/profile-media/companies/7",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			req := httptest.NewRequest(
				http.MethodPost,
				tt.path,
				strings.NewReader(`{"url":"https://example.com/image.jpg"}`),
			)

			rec := httptest.NewRecorder()

			r.ServeHTTP(rec, req)

			if rec.Code != http.StatusMethodNotAllowed {
				t.Fatalf(
					"legacy POST endpoint must return 405, got %d: %s",
					rec.Code,
					rec.Body.String(),
				)
			}
		})
	}
}

func TestProfileMediaFinalizeRoutesRemainRegistered(t *testing.T) {
	r := chi.NewRouter()

	authMiddleware := func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, req *http.Request) {
			next.ServeHTTP(w, req)
		})
	}

	RegisterFinalizeRoutes(
		r,
		NewFinalizeHandler(&mockFinalizeHTTPService{}),
		authMiddleware,
	)

	tests := []struct {
		name string
		path string
	}{
		{
			name: "personal finalisation",
			path: "/profile-media/me/finalize",
		},
		{
			name: "company finalisation",
			path: "/profile-media/companies/7/finalize",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			req := httptest.NewRequest(
				http.MethodPost,
				tt.path,
				strings.NewReader(`{}`),
			)

			rec := httptest.NewRecorder()

			r.ServeHTTP(rec, req)

			// An unauthenticated request reaches the handler and
			// receives 401, proving the route is registered.
			if rec.Code != http.StatusUnauthorized {
				t.Fatalf(
					"expected registered endpoint to return 401, got %d",
					rec.Code,
				)
			}
		})
	}
}
