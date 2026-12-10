package companyaccounts

import (
	"context"
	"database/sql"
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/DATA-DOG/go-sqlmock"
	"github.com/go-chi/chi/v5"
	"github.com/rodrigueghenda/jobira/internal/security/identity"
)

func TestDuoFinalAPIAcceptance(t *testing.T) {
	auth := func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(
			w http.ResponseWriter,
			r *http.Request,
		) {
			if r.Header.Get("X-Test-User") != "" {
				r = r.WithContext(identity.WithUser(
					r.Context(),
					identity.UserIdentity{
						UserID: 2,
						Role:   "cleaner",
					},
				))
			}

			next.ServeHTTP(w, r)
		})
	}

	request := func(
		t *testing.T,
		handler *DuoIntelligenceHandler,
		path string,
		authenticated bool,
		expected int,
	) *httptest.ResponseRecorder {
		t.Helper()

		router := chi.NewRouter()

		RegisterDuoIntelligenceRoutes(
			router, handler, auth,
		)

		req := httptest.NewRequest(
			http.MethodGet, path, nil,
		)

		if authenticated {
			req.Header.Set("X-Test-User", "2")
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

		return recorder
	}

	handler := &DuoIntelligenceHandler{}

	t.Run("01_dashboard_authentication", func(t *testing.T) {
		request(t, handler,
			"/duo-intelligence/10/dashboard",
			false, 401,
		)
	})

	t.Run("02_availability_authentication", func(t *testing.T) {
		request(t, handler,
			"/duo-intelligence/10/availability",
			false, 401,
		)
	})

	t.Run("03_invalid_workspace", func(t *testing.T) {
		for _, id := range []string{"0", "invalid", "-1"} {
			request(t, handler,
				"/duo-intelligence/"+id+"/dashboard",
				true, 400,
			)
		}
	})

	t.Run("04_missing_booking_period", func(t *testing.T) {
		request(t, handler,
			"/duo-intelligence/10/availability",
			true, 400,
		)
	})

	t.Run("05_invalid_booking_period", func(t *testing.T) {
		request(t, handler,
			"/duo-intelligence/10/availability"+
				"?start_at=invalid&end_at=invalid",
			true, 400,
		)
	})

	t.Run("06_past_booking_period", func(t *testing.T) {
		request(t, handler,
			"/duo-intelligence/10/availability"+
				"?start_at=2020-01-01T10:00:00Z"+
				"&end_at=2020-01-01T12:00:00Z",
			true, 400,
		)
	})

	t.Run("07_subscription_tiers", func(t *testing.T) {
		for tier, expected := range map[string]bool{
			"free":     false,
			"standard": true,
			"premium":  true,
			"expired":  false,
			"unknown":  false,
			"":         false,
		} {
			if duoIntelligenceTierAllowed(tier) != expected {
				t.Fatalf("Incorrect tier access: %s", tier)
			}
		}
	})

	t.Run("08_error_mapping_and_privacy", func(t *testing.T) {
		for _, tc := range []struct {
			err    error
			status int
		}{
			{ErrForbidden, 403},
			{ErrDuoSubscriptionRequired, 403},
			{ErrInvalidInput, 400},
			{errors.New("private database failure"), 500},
		} {
			recorder := httptest.NewRecorder()

			duoIntelligenceError(recorder, tc.err)

			if recorder.Code != tc.status {
				t.Fatalf("Incorrect status: %d", recorder.Code)
			}
		}

		recorder := request(t, handler,
			"/duo-intelligence/10/dashboard",
			false, 401,
		)

		if recorder.Header().Get("Cache-Control") != "no-store" {
			t.Fatal("Private response must not be cached")
		}
	})

	t.Run("09_workspace_authorization", func(t *testing.T) {
		db, mock, err := sqlmock.New()
		if err != nil {
			t.Fatal(err)
		}
		defer db.Close()

		mock.ExpectBegin()

		mock.ExpectQuery(
			`(?s)SELECT c.owner_id.*c.account_type = 'duo'.*requester.status = 'active'`,
		).
			WithArgs(uint(10), uint(2)).
			WillReturnError(sql.ErrNoRows)

		mock.ExpectRollback()

		repo := NewSQLRepository(db)

		err = repo.AuthorizeDuoIntelligence(
			context.Background(), 10, 2,
		)

		if !errors.Is(err, ErrForbidden) {
			t.Fatalf("Expected forbidden: %v", err)
		}

		if err := mock.ExpectationsWereMet(); err != nil {
			t.Fatal(err)
		}
	})

	t.Run("10_owner_subscription_shared_with_partner", func(t *testing.T) {
		for _, tier := range []string{"standard", "premium"} {
			db, mock, err := sqlmock.New()
			if err != nil {
				t.Fatal(err)
			}

			mock.ExpectBegin()

			mock.ExpectQuery(`SELECT c.owner_id`).
				WithArgs(uint(10), uint(2)).
				WillReturnRows(
					sqlmock.NewRows(
						[]string{"owner_id"},
					).AddRow(1),
				)

			mock.ExpectQuery(
				`(?s)SELECT role, COALESCE.*FROM users`,
			).
				WithArgs(uint(1)).
				WillReturnRows(
					sqlmock.NewRows([]string{
						"role", "account_family", "account_status",
					}).AddRow("cleaner", "duo", "active"),
				)

			mock.ExpectQuery(
				`(?s)SELECT sp.subscription_tier.*FROM user_subscriptions`,
			).
				WithArgs(uint(1), "cleaner", "duo").
				WillReturnRows(
					sqlmock.NewRows(
						[]string{"subscription_tier"},
					).AddRow(tier),
				)

			mock.ExpectCommit()

			repo := NewSQLRepository(db)

			err = repo.AuthorizeDuoIntelligence(
				context.Background(), 10, 2,
			)

			if err != nil {
				db.Close()
				t.Fatal(err)
			}

			if err := mock.ExpectationsWereMet(); err != nil {
				db.Close()
				t.Fatal(err)
			}

			db.Close()
		}
	})
}

type duoConflictAdapterFixture struct {
	excluded uint
	cleaner  uint
}

func (f *duoConflictAdapterFixture) HasScheduleConflict(
	ctx context.Context,
	cleanerID uint,
	start, end time.Time,
	excludeBookingID uint,
) (bool, error) {
	f.excluded = excludeBookingID
	f.cleaner = cleanerID
	return true, nil
}

func TestDuoConflictAdapter(t *testing.T) {
	fixture := &duoConflictAdapterFixture{
		excluded: 99,
	}

	adapter := duoScheduleConflictAdapter{
		repo: fixture,
	}

	start := time.Now().Add(time.Hour)

	conflict, err := adapter.HasScheduleConflict(
		context.Background(),
		7,
		start,
		start.Add(time.Hour),
	)

	if err != nil ||
		!conflict ||
		fixture.excluded != 0 ||
		fixture.cleaner != 7 {
		t.Fatal("Incorrect prospective booking conflict adapter")
	}
}
