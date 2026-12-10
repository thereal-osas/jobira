package propertyprofiles

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/DATA-DOG/go-sqlmock"
	"github.com/go-chi/chi/v5"
)

func TestPropertyReadinessAPIAcceptance(t *testing.T) {
	ctx := context.Background()

	router := chi.NewRouter()

	RegisterPropertyReadinessRoutes(
		router,
		NewPropertyReadinessHandler(nil),
		func(next http.Handler) http.Handler {
			return next
		},
	)

	request := func(method, path string) *httptest.ResponseRecorder {
		recorder := httptest.NewRecorder()

		router.ServeHTTP(
			recorder,
			httptest.NewRequest(method, path, nil),
		)

		return recorder
	}

	base := "/property-readiness/me"

	authorizationPattern := `(?s)SELECT EXISTS.*FROM users.*id = \$1.*role = 'client'.*account_family = 'business_client'.*account_status = 'active'`

	setup := func(t *testing.T) (*SQLRepository, sqlmock.Sqlmock) {
		t.Helper()

		db, mock, err := sqlmock.New()

		if err != nil {
			t.Fatal(err)
		}

		t.Cleanup(func() {
			if err := mock.ExpectationsWereMet(); err != nil {
				t.Error(err)
			}

			db.Close()
		})

		return NewSQLRepository(db), mock
	}

	t.Run("01_dashboard_authentication", func(t *testing.T) {
		result := request(
			http.MethodGet, base+"/dashboard",
		)

		if result.Code != 401 {
			t.Fatalf("Expected 401, got %d", result.Code)
		}
	})

	t.Run("02_schedule_authentication", func(t *testing.T) {
		result := request(
			http.MethodGet, base+"/schedule",
		)

		if result.Code != 401 {
			t.Fatalf("Expected 401, got %d", result.Code)
		}
	})

	t.Run("03_private_response_cache_policy", func(t *testing.T) {
		for _, path := range []string{
			"/dashboard", "/schedule",
		} {
			result := request(http.MethodGet, base+path)

			if result.Header().Get("Cache-Control") != "no-store" {
				t.Fatalf("Missing privacy header: %s", path)
			}
		}
	})

	t.Run("04_read_only_routes", func(t *testing.T) {
		for _, path := range []string{
			"/dashboard", "/schedule",
		} {
			for _, method := range []string{
				http.MethodPost,
				http.MethodPut,
				http.MethodPatch,
				http.MethodDelete,
			} {
				result := request(method, base+path)

				if result.Code != 405 {
					t.Fatalf("Unexpected mutation route: %s %s %d",
						method, path, result.Code)
				}
			}
		}
	})

	t.Run("05_invalid_owner_identifier", func(t *testing.T) {
		repo := NewSQLRepository(nil)

		err := repo.AuthorizePropertyReadinessAccess(ctx, 0)

		if !errors.Is(err, ErrInvalidInput) {
			t.Fatalf("Invalid owner accepted: %v", err)
		}
	})

	t.Run("06_free_and_unknown_tiers_denied", func(t *testing.T) {
		for _, tier := range []string{
			"", "free", "expired", "unknown", "enterprise",
		} {
			if propertyReadinessTierAllowed(tier) {
				t.Fatalf("Unauthorized tier accepted: %s", tier)
			}
		}
	})

	t.Run("07_standard_and_premium_allowed", func(t *testing.T) {
		for _, tier := range []string{
			"standard", "premium",
		} {
			if !propertyReadinessTierAllowed(tier) {
				t.Fatalf("Eligible tier denied: %s", tier)
			}
		}
	})

	t.Run("08_wrong_family_and_inactive_owner_denial", func(t *testing.T) {
		repo, mock := setup(t)

		mock.ExpectBegin()

		mock.ExpectQuery(authorizationPattern).
			WithArgs(2).
			WillReturnRows(
				sqlmock.NewRows([]string{"exists"}).
					AddRow(false),
			)

		mock.ExpectRollback()

		err := repo.AuthorizePropertyReadinessAccess(ctx, 2)

		if !errors.Is(err, ErrPropertyNotFound) {
			t.Fatalf("Unauthorized owner accepted: %v", err)
		}
	})

	t.Run("09_authorization_database_failure", func(t *testing.T) {
		repo, mock := setup(t)

		failure := errors.New("private database diagnostic")

		mock.ExpectBegin()

		mock.ExpectQuery(authorizationPattern).
			WithArgs(1).
			WillReturnError(failure)

		mock.ExpectRollback()

		err := repo.AuthorizePropertyReadinessAccess(ctx, 1)

		if !errors.Is(err, failure) {
			t.Fatalf("Authorization failure suppressed: %v", err)
		}
	})

	t.Run("10_error_mapping_and_privacy", func(t *testing.T) {
		for _, item := range []struct {
			err  error
			code int
		}{
			{ErrInvalidInput, 400},
			{ErrPropertyNotFound, 404},
			{ErrPropertyReadinessSubscriptionRequired, 403},
			{errors.New("private database diagnostic"), 500},
		} {
			recorder := httptest.NewRecorder()

			propertyReadinessError(recorder, item.err)

			if recorder.Code != item.code ||
				strings.Contains(
					recorder.Body.String(),
					"private database diagnostic",
				) {
				t.Fatalf("Incorrect error response: %d", recorder.Code)
			}
		}
	})
}
