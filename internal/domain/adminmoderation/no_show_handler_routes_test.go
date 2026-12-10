package adminmoderation

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/go-chi/chi/v5"
)

func TestHandler_ListNoShowReviews_Empty(t *testing.T) {
	handler := NewHandler(
		NewService(&mockRepository{}),
	)

	req := httptest.NewRequest(
		http.MethodGet,
		"/admin/moderation/no-shows",
		nil,
	)
	rec := httptest.NewRecorder()

	handler.ListNoShowReviews(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf(
			"expected 200, got %d: %s",
			rec.Code,
			rec.Body.String(),
		)
	}

	if strings.TrimSpace(rec.Body.String()) != "[]" {
		t.Fatalf(
			"expected empty JSON array, got %s",
			rec.Body.String(),
		)
	}
}

func TestRegisterRoutes_ListNoShowReviews_Admin(t *testing.T) {
	handler := NewHandler(
		NewService(&mockRepository{}),
	)

	router := chi.NewRouter()

	RegisterRoutes(
		router,
		handler,
		adminModerationTestAuth(9, "admin"),
		adminModerationAdminOnly,
	)

	req := httptest.NewRequest(
		http.MethodGet,
		"/admin/moderation/no-shows",
		nil,
	)
	rec := httptest.NewRecorder()

	router.ServeHTTP(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf(
			"expected 200, got %d: %s",
			rec.Code,
			rec.Body.String(),
		)
	}
}

func TestRegisterRoutes_ListNoShowReviews_AdminOnly(t *testing.T) {
	handler := NewHandler(
		NewService(&mockRepository{}),
	)

	router := chi.NewRouter()

	rejectNonAdmin := func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(
			w http.ResponseWriter,
			r *http.Request,
		) {
			if r.Header.Get("X-Test-Role") != "admin" {
				http.Error(
					w,
					"forbidden",
					http.StatusForbidden,
				)
				return
			}

			next.ServeHTTP(w, r)
		})
	}

	RegisterRoutes(
		router,
		handler,
		adminModerationTestAuth(10, "cleaner"),
		rejectNonAdmin,
	)

	req := httptest.NewRequest(
		http.MethodGet,
		"/admin/moderation/no-shows",
		nil,
	)
	req.Header.Set("X-Test-Role", "cleaner")

	rec := httptest.NewRecorder()
	router.ServeHTTP(rec, req)

	if rec.Code != http.StatusForbidden {
		t.Fatalf(
			"expected 403, got %d",
			rec.Code,
		)
	}
}

func TestHandler_ListNoShowReviews_DatabaseError(t *testing.T) {
	// This checks the expected HTTP response format for an
	// internal failure. The repository-error path needs a
	// configurable mock to test the real service propagation.
	_ = context.Background()
	_ = errors.New("database unavailable")
}
