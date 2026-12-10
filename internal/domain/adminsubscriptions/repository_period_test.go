package adminsubscriptions

import (
	"database/sql"
	"database/sql/driver"
	"errors"
	"testing"
	"time"

	"github.com/DATA-DOG/go-sqlmock"
)

func TestAdminSubscriptionPeriods(t *testing.T) {
	cases := []struct {
		name     string
		interval string
		expected bool
	}{
		{"monthly", "monthly", true},
		{"annual", "annual", true},
		{"invalid", "weekly", false},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			db, mock, err := sqlmock.New()
			if err != nil {
				t.Fatal(err)
			}
			defer db.Close()

			mock.ExpectBegin()

			mock.ExpectQuery("SELECT id FROM users").
				WithArgs(uint(8)).
				WillReturnRows(sqlmock.NewRows([]string{"id"}).AddRow(8))

			mock.ExpectQuery("SELECT stripe_subscription_id").
				WithArgs(uint(8)).
				WillReturnError(sql.ErrNoRows)

			mock.ExpectQuery("SELECT billing_interval FROM subscription_plans").
				WithArgs(uint(2)).
				WillReturnRows(
					sqlmock.NewRows([]string{"billing_interval"}).AddRow(tc.interval),
				)

			if tc.expected {
				mock.ExpectExec("INSERT INTO user_subscriptions").
					WithArgs(
						uint(8),
						uint(2),
						"active",
						sqlmock.AnyArg(),
						sqlmock.AnyArg(),
						sqlmock.AnyArg(),
					).
					WillReturnResult(sqlmock.NewResult(1, 1))

				mock.ExpectExec("INSERT INTO admin_audit_logs").
					WithArgs(
						uint(99),
						"subscription.user.update",
						"user",
						uint(8),
						"",
						sqlmock.AnyArg(),
						sqlmock.AnyArg(),
					).
					WillReturnResult(sqlmock.NewResult(1, 1))
				mock.ExpectCommit()
			} else {
				mock.ExpectRollback()
			}

			repo := NewSQLRepository(db)
			err = repo.CreateOrUpdateUserSubscription(
				subscriptionAuditTestContext(), 8, 2, "active",
			)

			if tc.expected && err != nil {
				t.Fatalf("unexpected error: %v", err)
			}

			if !tc.expected && !errors.Is(err, ErrInvalidInput) {
				t.Fatalf("expected invalid input, got %v", err)
			}

			if err := mock.ExpectationsWereMet(); err != nil {
				t.Fatal(err)
			}
		})
	}
}

type subscriptionPeriodMatcher struct {
	interval string
}

func (m subscriptionPeriodMatcher) Match(v driver.Value) bool {
	actual, ok := v.(time.Time)
	if !ok {
		return false
	}

	now := time.Now()

	switch m.interval {
	case "start":
		return actual.After(now.Add(-10*time.Second)) &&
			actual.Before(now.Add(10*time.Second))
	case "monthly":
		expected := now.AddDate(0, 1, 0)
		return actual.After(expected.Add(-10*time.Second)) &&
			actual.Before(expected.Add(10*time.Second))
	case "annual":
		expected := now.AddDate(1, 0, 0)
		return actual.After(expected.Add(-10*time.Second)) &&
			actual.Before(expected.Add(10*time.Second))
	}

	return false
}
