package adminsubscriptions

import (
	"errors"
	"testing"
	"time"

	"github.com/DATA-DOG/go-sqlmock"
)

func TestSQLRepository_RejectsExpiredStripeManagedSubscription(t *testing.T) {
	db, mock, err := sqlmock.New()
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()

	now := time.Now()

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
				"sub_expired_test_123",
				2,
				"expired",
				now.AddDate(0, -2, 0),
				now.Add(-24*time.Hour),
			),
		)

	mock.ExpectRollback()

	repo := NewSQLRepository(db)

	err = repo.CreateOrUpdateUserSubscription(
		subscriptionAuditTestContext(),
		8,
		2,
		"active",
	)

	if !errors.Is(err, ErrStripeManagedSubscription) {
		t.Fatalf(
			"expected Stripe-managed subscription protection, got %v",
			err,
		)
	}

	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatal(err)
	}
}
