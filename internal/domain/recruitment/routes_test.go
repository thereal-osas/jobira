package recruitment

import (
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/go-chi/chi/v5"
	"github.com/rodrigueghenda/jobira/internal/security/identity"
)

func TestRecruitmentRoutesRegistered(t *testing.T) {
	repository := &recordingConfirmationRepository{
		outcome: confirmedHiringOutcome(),
	}

	service := NewHiringConfirmationService(repository, nil)
	handler := NewHandler(service)

	authMiddleware := func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			user := identity.UserIdentity{
				UserID: 12,
				Role:   "company",
			}

			ctx := identity.WithUser(r.Context(), user)
			next.ServeHTTP(w, r.WithContext(ctx))
		})
	}

	router := chi.NewRouter()
	RegisterRoutes(router, handler, authMiddleware)

	rec := sendConfirmationRequest(
		t,
		router,
		"/recruitment/applications/25/confirm",
		`{"company_id":7,"employment_type":"full_time"}`,
	)

	if rec.Code != http.StatusCreated {
		t.Fatalf(
			"expected registered endpoint to return 201, got %d: %s",
			rec.Code,
			rec.Body.String(),
		)
	}
}

func TestRecruitmentRoutesRequireAuthentication(t *testing.T) {
	repository := &recordingConfirmationRepository{
		outcome: confirmedHiringOutcome(),
	}

	service := NewHiringConfirmationService(repository, nil)
	handler := NewHandler(service)

	authMiddleware := func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if r.Header.Get("Authorization") == "" {
				http.Error(w, "unauthorized", http.StatusUnauthorized)
				return
			}

			ctx := identity.WithUser(
				r.Context(),
				identity.UserIdentity{UserID: 12},
			)

			next.ServeHTTP(w, r.WithContext(ctx))
		})
	}

	router := chi.NewRouter()
	RegisterRoutes(router, handler, authMiddleware)

	req := httptest.NewRequest(
		http.MethodPost,
		"/recruitment/applications/25/confirm",
		nil,
	)

	rec := httptest.NewRecorder()
	router.ServeHTTP(rec, req)

	if rec.Code != http.StatusUnauthorized {
		t.Fatalf("expected 401, got %d", rec.Code)
	}

	if repository.calls != 0 {
		t.Fatal("unauthenticated request reached repository")
	}
}
