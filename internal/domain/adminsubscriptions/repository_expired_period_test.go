package adminsubscriptions

import (
	"testing"
	"time"

	"github.com/DATA-DOG/go-sqlmock"
)

func TestSQLRepository_ReactivatesExpiredSubscription(t *testing.T) {
	db, mock, err := sqlmock.New()
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()

	now := time.Now()
	originalStart := now.AddDate(0, -2, 0)
	expiredEnd := now.Add(-24 * time.Hour)

	mock.ExpectBegin()

	mock.ExpectQuery("SELECT id FROM users").
		WithArgs(uint(8)).
		WillReturnRows(
			sqlmock.NewRows([]string{"id"}).AddRow(8),
		)

	mock.ExpectQuery("SELECT stripe_subscription_id").
		WithArgs(uint(8)).
		WillReturnRows(
			sqlmock.NewRows([]string{
				"stripe_subscription_id",
				"plan_id",
				"status",
				"current_period_start",
				"current_period_end",
			}).AddRow(
				nil,
				2,
				"active",
				originalStart,
				expiredEnd,
			),
		)

	mock.ExpectQuery("SELECT billing_interval FROM subscription_plans").
		WithArgs(uint(2)).
		WillReturnRows(
			sqlmock.NewRows([]string{"billing_interval"}).
				AddRow("monthly"),
		)

	mock.ExpectExec("INSERT INTO user_subscriptions").
		WithArgs(
			uint(8),
			uint(2),
			"active",
			sqlmock.AnyArg(),
			subscriptionPeriodMatcher{interval: "start"},
			subscriptionPeriodMatcher{interval: "monthly"},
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

	repo := NewSQLRepository(db)

	err = repo.CreateOrUpdateUserSubscription(
		subscriptionAuditTestContext(), 8, 2, "active",
	)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatal(err)
	}
}
