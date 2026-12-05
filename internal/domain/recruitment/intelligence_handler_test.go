package recruitment

import (
	"context"
	"database/sql"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/DATA-DOG/go-sqlmock"
	"github.com/go-chi/chi/v5"
)

func TestRecruitmentIntelligenceAPIAcceptance(t *testing.T) {
	ctx := context.Background()

	router := chi.NewRouter()

	RegisterIntelligenceRoutes(
		router,
		NewIntelligenceHandler(nil),
		func(next http.Handler) http.Handler {
			return next
		},
	)

	request := func(path string) *httptest.ResponseRecorder {
		recorder := httptest.NewRecorder()

		router.ServeHTTP(
			recorder,
			httptest.NewRequest(http.MethodGet, path, nil),
		)

		return recorder
	}

	t.Run("01_dashboard_authentication", func(t *testing.T) {
		result := request("/recruitment-intelligence/10/dashboard")

		if result.Code != 401 {
			t.Fatalf("Expected 401, got %d", result.Code)
		}
	})

	t.Run("02_performance_authentication", func(t *testing.T) {
		result := request("/recruitment-intelligence/10/performance")

		if result.Code != 401 {
			t.Fatalf("Expected 401, got %d", result.Code)
		}
	})

	t.Run("03_private_response_cache_policy", func(t *testing.T) {
		for _, endpoint := range []string{
			"dashboard", "performance",
		} {
			result := request(
				"/recruitment-intelligence/10/" + endpoint,
			)

			if result.Header().Get("Cache-Control") != "no-store" {
				t.Fatal("Private recruitment cache policy missing")
			}
		}
	})

	t.Run("04_read_only_routes", func(t *testing.T) {
		for _, method := range []string{
			http.MethodPost,
			http.MethodPut,
			http.MethodPatch,
			http.MethodDelete,
		} {
			recorder := httptest.NewRecorder()

			router.ServeHTTP(
				recorder,
				httptest.NewRequest(
					method,
					"/recruitment-intelligence/10/dashboard",
					nil,
				),
			)

			if recorder.Code != 405 {
				t.Fatalf("Unexpected mutation route: %s %d",
					method, recorder.Code)
			}
		}
	})

	t.Run("05_invalid_identifier_authorization", func(t *testing.T) {
		repo := NewSQLRepository(nil)

		for _, ids := range [][2]uint{
			{0, 1}, {1, 0}, {0, 0},
		} {
			err := repo.AuthorizeRecruitmentIntelligence(
				ctx, ids[0], ids[1],
			)

			if !errors.Is(err, ErrInvalidOutcome) {
				t.Fatalf("Invalid identifiers accepted: %v", err)
			}
		}
	})

	t.Run("06_free_and_unknown_tiers_denied", func(t *testing.T) {
		for _, tier := range []string{
			"", "free", "trial", "expired", "unknown",
		} {
			if recruitmentIntelligenceTierAllowed(tier) {
				t.Fatalf("Unexpected entitlement: %s", tier)
			}
		}
	})

	t.Run("07_standard_and_premium_allowed", func(t *testing.T) {
		for _, tier := range []string{"standard", "premium"} {
			if !recruitmentIntelligenceTierAllowed(tier) {
				t.Fatalf("Paid tier denied: %s", tier)
			}
		}
	})

	t.Run("08_non_owner_and_wrong_family_denial", func(t *testing.T) {
		db, mock, err := sqlmock.New()
		if err != nil {
			t.Fatal(err)
		}
		defer db.Close()

		mock.ExpectBegin()

		mock.ExpectQuery(
			`(?s)SELECT c.owner_id.*c.id = \$1.*c.owner_id = \$2.*c.account_type = 'recruiter'.*owner.role = 'recruiter'.*owner.account_family = 'recruiter'.*owner.account_status = 'active'.*FOR SHARE`,
		).WithArgs(10, 2).
			WillReturnError(sql.ErrNoRows)

		mock.ExpectRollback()

		err = NewSQLRepository(db).
			AuthorizeRecruitmentIntelligence(ctx, 10, 2)

		if !errors.Is(err, ErrHiringForbidden) {
			t.Fatalf("Unauthorized access: %v", err)
		}

		if err := mock.ExpectationsWereMet(); err != nil {
			t.Fatal(err)
		}
	})

	t.Run("09_authorization_database_failure", func(t *testing.T) {
		db, mock, err := sqlmock.New()
		if err != nil {
			t.Fatal(err)
		}
		defer db.Close()

		failure := errors.New("database unavailable")

		mock.ExpectBegin().WillReturnError(failure)

		err = NewSQLRepository(db).
			AuthorizeRecruitmentIntelligence(ctx, 10, 1)

		if !errors.Is(err, failure) {
			t.Fatalf("Database failure suppressed: %v", err)
		}

		if err := mock.ExpectationsWereMet(); err != nil {
			t.Fatal(err)
		}
	})

	t.Run("10_error_mapping_and_privacy", func(t *testing.T) {
		for _, item := range []struct {
			err    error
			status int
		}{
			{ErrInvalidOutcome, 400},
			{ErrHiringForbidden, 403},
			{ErrRecruitmentIntelligenceSubscriptionRequired, 403},
			{errors.New("private database diagnostic"), 500},
		} {
			recorder := httptest.NewRecorder()

			recruitmentIntelligenceError(recorder, item.err)

			if recorder.Code != item.status {
				t.Fatalf("Incorrect status: %d", recorder.Code)
			}

			if strings.Contains(
				recorder.Body.String(),
				"private database diagnostic",
			) {
				t.Fatal("Internal database details exposed")
			}
		}
	})
}
