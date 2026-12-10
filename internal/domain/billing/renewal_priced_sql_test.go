package billing

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/DATA-DOG/go-sqlmock"
)

func TestPricedRenewalRejectsInvalidPlan(t *testing.T) {
	repo := &SQLRepository{}

	start := time.Now().UTC()
	end := start.AddDate(0, 1, 0)

	tests := []struct {
		planID  uint
		priceID string
	}{
		{0, "price_valid"},
		{2, ""},
		{2, " "},
	}

	for _, test := range tests {
		err := repo.RenewUserSubscriptionWithPlan(
			context.Background(),
			"cus_123",
			"sub_123",
			start,
			end,
			test.planID,
			test.priceID,
		)

		if !errors.Is(err, ErrInvalidInput) {
			t.Fatalf("expected invalid input, got %v", err)
		}
	}
}

func expectPricedRenewalOwner(mock sqlmock.Sqlmock) {
	mock.ExpectBegin()

	mock.ExpectQuery(
		`(?s)SELECT user_id.*FROM billing_customers`,
	).
		WithArgs("cus_123").
		WillReturnRows(
			sqlmock.NewRows([]string{"user_id"}).
				AddRow(19),
		)

	mock.ExpectQuery(
		`SELECT id FROM users WHERE id = \$1 FOR UPDATE`,
	).
		WithArgs(uint(19)).
		WillReturnRows(
			sqlmock.NewRows([]string{"id"}).
				AddRow(19),
		)
}

func TestPricedRenewalAtomicPlanAndPeriod(t *testing.T) {
	repo, mock := newBillingRepositoryTest(t)

	start := time.Date(
		2026, 11, 25, 12, 0, 0, 0, time.UTC,
	)

	end := start.AddDate(0, 1, 0)

	expectPricedRenewalOwner(mock)

	mock.ExpectQuery(
		`(?s)SELECT EXISTS.*FROM subscription_plans.*id = \$1.*stripe_price_id = \$2.*is_active = true`,
	).
		WithArgs(uint(3), "price_annual").
		WillReturnRows(
			sqlmock.NewRows([]string{"exists"}).
				AddRow(true),
		)

	mock.ExpectQuery(familySecurityQuery).
		WithArgs(uint(19), "sub_123", uint(3)).
		WillReturnRows(
			familySecurityRows().AddRow(
				"cleaner",
				"solo",
				"cleaner",
				"solo",
			),
		)

	mock.ExpectExec(
		`(?s)UPDATE user_subscriptions.*plan_id = \$7.*FROM subscription_plans.*id = \$7.*stripe_price_id = \$8.*is_active = true`,
	).
		WithArgs(
			start,
			end,
			sqlmock.AnyArg(),
			"sub_123",
			uint(19),
			"cus_123",
			uint(3),
			"price_annual",
		).
		WillReturnResult(
			sqlmock.NewResult(0, 1),
		)

	mock.ExpectCommit()

	err := repo.RenewUserSubscriptionWithPlan(
		context.Background(),
		"cus_123",
		"sub_123",
		start,
		end,
		3,
		"price_annual",
	)

	if err != nil {
		t.Fatal(err)
	}

	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatal(err)
	}
}

func TestPricedRenewalRollsBackDatabaseFailure(t *testing.T) {
	repo, mock := newBillingRepositoryTest(t)

	start := time.Date(
		2026, 11, 25, 12, 0, 0, 0, time.UTC,
	)

	end := start.AddDate(0, 1, 0)

	databaseErr := errors.New("simulated renewal failure")

	expectPricedRenewalOwner(mock)

	mock.ExpectQuery(
		`(?s)SELECT EXISTS.*FROM subscription_plans.*id = \$1.*stripe_price_id = \$2.*is_active = true`,
	).
		WithArgs(uint(3), "price_annual").
		WillReturnRows(
			sqlmock.NewRows([]string{"exists"}).
				AddRow(true),
		)

	mock.ExpectQuery(familySecurityQuery).
		WithArgs(uint(19), "sub_123", uint(3)).
		WillReturnRows(
			familySecurityRows().AddRow(
				"cleaner",
				"solo",
				"cleaner",
				"solo",
			),
		)

	mock.ExpectExec(
		`(?s)UPDATE user_subscriptions.*plan_id = \$7`,
	).
		WithArgs(
			start,
			end,
			sqlmock.AnyArg(),
			"sub_123",
			uint(19),
			"cus_123",
			uint(3),
			"price_annual",
		).
		WillReturnError(databaseErr)

	mock.ExpectRollback()

	err := repo.RenewUserSubscriptionWithPlan(
		context.Background(),
		"cus_123",
		"sub_123",
		start,
		end,
		3,
		"price_annual",
	)

	if !errors.Is(err, databaseErr) {
		t.Fatalf("expected database error, got %v", err)
	}

	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatal(err)
	}
}
