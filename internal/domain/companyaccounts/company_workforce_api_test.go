package companyaccounts

import (
	"context"
	"database/sql"
	"errors"
	"net/http"
	"net/http/httptest"
	"net/url"
	"testing"
	"time"

	"github.com/DATA-DOG/go-sqlmock"
	"github.com/go-chi/chi/v5"
	"github.com/rodrigueghenda/jobira/internal/security/identity"
)

func TestCompanyWorkforceAPIAcceptance(t *testing.T) {
	auth := func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(
			w http.ResponseWriter,
			r *http.Request,
		) {
			if r.Header.Get("X-Test-User") != "" {
				r = r.WithContext(identity.WithUser(
					r.Context(),
					identity.UserIdentity{
						UserID: 1,
						Role:   "company",
					},
				))
			}

			next.ServeHTTP(w, r)
		})
	}

	request := func(
		t *testing.T,
		handler *CompanyWorkforceHandler,
		path string,
		authenticated bool,
		expected int,
	) *httptest.ResponseRecorder {
		t.Helper()

		router := chi.NewRouter()

		RegisterCompanyWorkforceRoutes(
			router, handler, auth,
		)

		req := httptest.NewRequest(
			http.MethodGet, path, nil,
		)

		if authenticated {
			req.Header.Set("X-Test-User", "1")
		}

		recorder := httptest.NewRecorder()
		router.ServeHTTP(recorder, req)

		if recorder.Code != expected {
			t.Fatalf("Expected %d, got %d: %s",
				expected, recorder.Code,
				recorder.Body.String())
		}

		return recorder
	}

	handler := &CompanyWorkforceHandler{}
	base := "/company-workforce/10"

	start := time.Now().UTC().Add(48 * time.Hour)
	end := start.Add(2 * time.Hour)

	period := "?start_at=" +
		url.QueryEscape(start.Format(time.RFC3339)) +
		"&end_at=" +
		url.QueryEscape(end.Format(time.RFC3339))

	t.Run("01_dashboard_authentication", func(t *testing.T) {
		request(t, handler, base+"/dashboard", false, 401)
	})

	t.Run("02_capacity_authentication", func(t *testing.T) {
		request(t, handler, base+"/capacity", false, 401)
		request(t, handler, base+"/talent-pool", false, 401)
	})

	t.Run("03_invalid_workspace", func(t *testing.T) {
		for _, id := range []string{"0", "invalid", "-1"} {
			request(t, handler,
				"/company-workforce/"+id+"/dashboard",
				true, 400)
		}
	})

	t.Run("04_missing_period", func(t *testing.T) {
		request(t, handler, base+"/capacity", true, 400)
	})

	t.Run("05_invalid_required_members", func(t *testing.T) {
		for _, count := range []string{"", "0", "-1", "invalid"} {
			request(t, handler,
				base+"/capacity"+period+
					"&required_members="+count,
				true, 400)
		}
	})

	t.Run("06_past_booking_period", func(t *testing.T) {
		request(t, handler,
			base+"/capacity"+
				"?start_at=2020-01-01T10:00:00Z"+
				"&end_at=2020-01-01T12:00:00Z"+
				"&required_members=2",
			true, 400)
	})

	t.Run("07_subscription_policy", func(t *testing.T) {
		for tier, expected := range map[string]bool{
			"free":     false,
			"standard": true,
			"premium":  true,
			"expired":  false,
			"unknown":  false,
			"":         false,
		} {
			if companyWorkforceTierAllowed(tier) != expected {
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
			{ErrCompanyWorkforceSubscriptionRequired, 403},
			{ErrInvalidInput, 400},
			{errors.New("database failure"), 500},
		} {
			recorder := httptest.NewRecorder()
			companyWorkforceError(recorder, tc.err)

			if recorder.Code != tc.status {
				t.Fatalf("Incorrect status: %d", recorder.Code)
			}
		}

		recorder := request(
			t, handler, base+"/dashboard", false, 401,
		)

		if recorder.Header().Get("Cache-Control") != "no-store" {
			t.Fatal("Private response is cacheable")
		}
	})

	t.Run("09_non_owner_denial", func(t *testing.T) {
		db, mock, err := sqlmock.New()
		if err != nil {
			t.Fatal(err)
		}
		defer db.Close()

		mock.ExpectBegin()

		mock.ExpectQuery(
			`(?s)SELECT c.owner_id.*c.owner_id = \$2.*c.account_type = 'company'.*requester.role = 'owner'`,
		).WithArgs(10, 2).
			WillReturnError(sql.ErrNoRows)

		mock.ExpectRollback()

		err = NewSQLRepository(db).
			AuthorizeCompanyWorkforce(
				context.Background(), 10, 2,
			)

		if !errors.Is(err, ErrForbidden) {
			t.Fatalf("Expected forbidden: %v", err)
		}

		if err := mock.ExpectationsWereMet(); err != nil {
			t.Fatal(err)
		}
	})

	t.Run("10_paid_owner_entitlement", func(t *testing.T) {
		for _, tier := range []string{"standard", "premium"} {
			db, mock, err := sqlmock.New()
			if err != nil {
				t.Fatal(err)
			}

			mock.ExpectBegin()

			mock.ExpectQuery(`SELECT c.owner_id`).
				WithArgs(10, 1).
				WillReturnRows(
					sqlmock.NewRows([]string{"owner_id"}).
						AddRow(1),
				)

			mock.ExpectQuery(
				`(?s)SELECT role, COALESCE.*FROM users`,
			).WithArgs(1).
				WillReturnRows(
					sqlmock.NewRows([]string{
						"role", "account_family", "account_status",
					}).AddRow("company", "company", "active"),
				)

			mock.ExpectQuery(
				`(?s)SELECT sp.subscription_tier.*FROM user_subscriptions`,
			).WithArgs(1, "company", "company").
				WillReturnRows(
					sqlmock.NewRows([]string{"subscription_tier"}).
						AddRow(tier),
				)

			mock.ExpectCommit()

			err = NewSQLRepository(db).
				AuthorizeCompanyWorkforce(
					context.Background(), 10, 1,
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
