package billing

import (
	"context"
	"database/sql"
	"errors"
	"regexp"
	"testing"
	"time"

	"github.com/DATA-DOG/go-sqlmock"
)

func newBillingRepositoryTest(
	t *testing.T,
) (*SQLRepository, sqlmock.Sqlmock) {
	t.Helper()

	db, mock, err := sqlmock.New()
	if err != nil {
		t.Fatalf(
			"failed creating sqlmock: %v",
			err,
		)
	}

	return NewSQLRepository(db), mock
}

func TestNewSQLRepository(t *testing.T) {
	db, _, err := sqlmock.New()
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()

	repo := NewSQLRepository(db)

	if repo == nil {
		t.Fatal("expected repository")
	}

	if repo.db != db {
		t.Fatal("expected supplied database")
	}
}

func TestSQLRepository_GetPlanByID_Success(t *testing.T) {
	repo, mock := newBillingRepositoryTest(t)

	mock.ExpectQuery(
		`(?s)SELECT.*FROM subscription_plans.*WHERE id = \$1.*is_active = true`,
	).
		WithArgs(uint(2)).
		WillReturnRows(
			sqlmock.NewRows(
				[]string{
					"id",
					"name",
					"role_type",
					"price_pence",
					"stripe_price_id",
				},
			).AddRow(
				2,
				"Standard",
				"cleaner",
				1799,
				"price_123",
			),
		)

	plan, err := repo.GetPlanByID(
		context.Background(),
		2,
	)

	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	if plan.ID != 2 {
		t.Fatalf(
			"expected ID 2 got %d",
			plan.ID,
		)
	}
}

func TestSQLRepository_GetPlanByID_NotFound(t *testing.T) {
	repo, mock := newBillingRepositoryTest(t)

	mock.ExpectQuery(
		`(?s)SELECT.*FROM subscription_plans.*WHERE id = \$1`,
	).
		WithArgs(uint(999)).
		WillReturnError(sql.ErrNoRows)

	_, err := repo.GetPlanByID(
		context.Background(),
		999,
	)

	if !errors.Is(err, ErrPlanNotFound) {
		t.Fatalf(
			"expected ErrPlanNotFound got %v",
			err,
		)
	}
}

func TestSQLRepository_GetPlanByID_Error(t *testing.T) {
	repo, mock := newBillingRepositoryTest(t)

	dbErr := errors.New("database failed")

	mock.ExpectQuery(
		`(?s)SELECT.*FROM subscription_plans.*WHERE id = \$1`,
	).
		WithArgs(uint(2)).
		WillReturnError(dbErr)

	_, err := repo.GetPlanByID(
		context.Background(),
		2,
	)

	if !errors.Is(err, dbErr) {
		t.Fatalf(
			"expected database error got %v",
			err,
		)
	}
}

func TestSQLRepository_GetUserEmail_Success(t *testing.T) {
	repo, mock := newBillingRepositoryTest(t)

	mock.ExpectQuery(
		`(?s)SELECT email.*FROM users.*WHERE id = \$1`,
	).
		WithArgs(uint(5)).
		WillReturnRows(
			sqlmock.NewRows(
				[]string{"email"},
			).AddRow("user@example.com"),
		)

	email, err := repo.GetUserEmail(
		context.Background(),
		5,
	)

	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	if email != "user@example.com" {
		t.Fatalf(
			"unexpected email %q",
			email,
		)
	}
}

func TestSQLRepository_GetUserEmail_Error(t *testing.T) {
	repo, mock := newBillingRepositoryTest(t)

	dbErr := errors.New("database failed")

	mock.ExpectQuery(
		`(?s)SELECT email.*FROM users.*WHERE id = \$1`,
	).
		WithArgs(uint(5)).
		WillReturnError(dbErr)

	_, err := repo.GetUserEmail(
		context.Background(),
		5,
	)

	if !errors.Is(err, dbErr) {
		t.Fatalf(
			"expected database error got %v",
			err,
		)
	}
}

func TestSQLRepository_GetStripeCustomerID_Success(
	t *testing.T,
) {
	repo, mock := newBillingRepositoryTest(t)

	mock.ExpectQuery(
		`(?s)SELECT stripe_customer_id.*FROM billing_customers.*WHERE user_id = \$1`,
	).
		WithArgs(uint(5)).
		WillReturnRows(
			sqlmock.NewRows(
				[]string{"stripe_customer_id"},
			).AddRow("cus_123"),
		)

	id, err := repo.GetStripeCustomerID(
		context.Background(),
		5,
	)

	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	if id != "cus_123" {
		t.Fatalf(
			"expected cus_123 got %q",
			id,
		)
	}
}

func TestSQLRepository_GetStripeCustomerID_NotFound(
	t *testing.T,
) {
	repo, mock := newBillingRepositoryTest(t)

	mock.ExpectQuery(
		`(?s)SELECT stripe_customer_id.*FROM billing_customers.*WHERE user_id = \$1`,
	).
		WithArgs(uint(5)).
		WillReturnError(sql.ErrNoRows)

	_, err := repo.GetStripeCustomerID(
		context.Background(),
		5,
	)

	if !errors.Is(err, ErrCustomerNotFound) {
		t.Fatalf(
			"expected ErrCustomerNotFound got %v",
			err,
		)
	}
}

func TestSQLRepository_GetStripeCustomerID_Error(
	t *testing.T,
) {
	repo, mock := newBillingRepositoryTest(t)

	dbErr := errors.New("database failed")

	mock.ExpectQuery(
		`(?s)SELECT stripe_customer_id.*FROM billing_customers.*WHERE user_id = \$1`,
	).
		WithArgs(uint(5)).
		WillReturnError(dbErr)

	_, err := repo.GetStripeCustomerID(
		context.Background(),
		5,
	)

	if !errors.Is(err, dbErr) {
		t.Fatalf(
			"expected database error got %v",
			err,
		)
	}
}

func TestSQLRepository_UpsertBillingCustomer_Success(t *testing.T) {
	repo, mock := newBillingRepositoryTest(t)

	mock.ExpectBegin()

	mock.ExpectQuery(
		`SELECT id FROM users WHERE id = \$1 FOR UPDATE`,
	).
		WithArgs(uint(5)).
		WillReturnRows(
			sqlmock.NewRows([]string{"id"}).AddRow(5),
		)

	// No existing Stripe customer mapping.
	mock.ExpectQuery(
		`(?s)SELECT stripe_customer_id.*FROM billing_customers.*WHERE user_id = \$1`,
	).
		WithArgs(uint(5)).
		WillReturnError(sql.ErrNoRows)

	mock.ExpectExec(
		`(?s)INSERT INTO billing_customers.*ON CONFLICT \(user_id\).*DO UPDATE`,
	).
		WithArgs(
			uint(5),
			"user@example.com",
			"cus_123",
			sqlmock.AnyArg(),
		).
		WillReturnResult(sqlmock.NewResult(1, 1))

	mock.ExpectCommit()

	err := repo.UpsertBillingCustomer(
		context.Background(),
		5,
		"user@example.com",
		"cus_123",
	)

	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatalf("unmet SQL expectations: %v", err)
	}
}

func TestSQLRepository_UpsertBillingCustomer_Error(t *testing.T) {
	repo, mock := newBillingRepositoryTest(t)

	dbErr := errors.New("insert failed")

	mock.ExpectBegin()

	// Lock the account owner.
	mock.ExpectQuery(
		`SELECT id FROM users WHERE id = \$1 FOR UPDATE`,
	).
		WithArgs(uint(5)).
		WillReturnRows(
			sqlmock.NewRows([]string{"id"}).AddRow(5),
		)

	// No existing Stripe customer mapping.
	mock.ExpectQuery(
		`(?s)SELECT stripe_customer_id.*FROM billing_customers.*WHERE user_id = \$1`,
	).
		WithArgs(uint(5)).
		WillReturnError(sql.ErrNoRows)

	// Simulate a database failure during insertion.
	mock.ExpectExec(
		`(?s)INSERT INTO billing_customers.*ON CONFLICT \(user_id\).*DO UPDATE`,
	).
		WithArgs(
			uint(5),
			"user@example.com",
			"cus_123",
			sqlmock.AnyArg(),
		).
		WillReturnError(dbErr)

	mock.ExpectRollback()

	err := repo.UpsertBillingCustomer(
		context.Background(),
		5,
		"user@example.com",
		"cus_123",
	)

	if !errors.Is(err, dbErr) {
		t.Fatalf("expected database error, got %v", err)
	}

	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatalf("unmet SQL expectations: %v", err)
	}
}

func TestSQLRepository_UpsertBillingCustomer_Conflict(t *testing.T) {
	repo, mock := newBillingRepositoryTest(t)

	mock.ExpectBegin()

	mock.ExpectQuery(
		`SELECT id FROM users WHERE id = \$1 FOR UPDATE`,
	).
		WithArgs(uint(5)).
		WillReturnRows(
			sqlmock.NewRows([]string{"id"}).AddRow(5),
		)

	mock.ExpectQuery(
		`(?s)SELECT stripe_customer_id.*FROM billing_customers.*WHERE user_id = \$1`,
	).
		WithArgs(uint(5)).
		WillReturnRows(
			sqlmock.NewRows([]string{"stripe_customer_id"}).
				AddRow("cus_existing"),
		)

	mock.ExpectRollback()

	err := repo.UpsertBillingCustomer(
		context.Background(),
		5,
		"user@example.com",
		"cus_different",
	)

	if !errors.Is(err, ErrCustomerConflict) {
		t.Fatalf("expected ErrCustomerConflict, got %v", err)
	}

	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatalf("unmet SQL expectations: %v", err)
	}
}

func TestSQLRepository_UpsertBillingCustomer_SameCustomer(t *testing.T) {
	repo, mock := newBillingRepositoryTest(t)

	mock.ExpectBegin()

	// Lock the Jobira account owner.
	mock.ExpectQuery(
		`SELECT id FROM users WHERE id = \$1 FOR UPDATE`,
	).
		WithArgs(uint(5)).
		WillReturnRows(
			sqlmock.NewRows([]string{"id"}).AddRow(5),
		)

	// The existing mapping belongs to the same Stripe customer.
	mock.ExpectQuery(
		`(?s)SELECT stripe_customer_id.*FROM billing_customers.*WHERE user_id = \$1`,
	).
		WithArgs(uint(5)).
		WillReturnRows(
			sqlmock.NewRows([]string{"stripe_customer_id"}).
				AddRow("cus_123"),
		)

	// Updating the same customer mapping is permitted.
	mock.ExpectExec(
		`(?s)INSERT INTO billing_customers.*ON CONFLICT \(user_id\).*DO UPDATE`,
	).
		WithArgs(
			uint(5),
			"user@example.com",
			"cus_123",
			sqlmock.AnyArg(),
		).
		WillReturnResult(sqlmock.NewResult(0, 1))

	mock.ExpectCommit()

	err := repo.UpsertBillingCustomer(
		context.Background(),
		5,
		"user@example.com",
		"cus_123",
	)

	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatalf("unmet SQL expectations: %v", err)
	}
}

func TestSQLRepository_SaveCheckoutSession_Success(
	t *testing.T,
) {
	repo, mock := newBillingRepositoryTest(t)

	now := time.Now()

	record := &CheckoutSessionRecord{
		UserID:               5,
		PlanID:               2,
		StripeSessionID:      "cs_123",
		StripeCustomerID:     "cus_123",
		StripeSubscriptionID: "",
		Status:               "created",
	}

	mock.ExpectQuery(
		`(?s)INSERT INTO billing_checkout_sessions.*RETURNING id, created_at, updated_at`,
	).
		WithArgs(
			record.UserID,
			record.PlanID,
			record.StripeSessionID,
			record.StripeCustomerID,
			record.StripeSubscriptionID,
			record.Status,
			sqlmock.AnyArg(),
		).
		WillReturnRows(
			sqlmock.NewRows(
				[]string{
					"id",
					"created_at",
					"updated_at",
				},
			).AddRow(
				10,
				now,
				now,
			),
		)

	err := repo.SaveCheckoutSession(
		context.Background(),
		record,
	)

	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	if record.ID != 10 {
		t.Fatalf(
			"expected ID 10 got %d",
			record.ID,
		)
	}
}

func TestSQLRepository_SaveCheckoutSession_Error(
	t *testing.T,
) {
	repo, mock := newBillingRepositoryTest(t)

	record := &CheckoutSessionRecord{
		UserID:          5,
		PlanID:          2,
		StripeSessionID: "cs_123",
		Status:          "created",
	}

	dbErr := errors.New("insert failed")

	mock.ExpectQuery(
		`(?s)INSERT INTO billing_checkout_sessions`,
	).
		WithArgs(
			record.UserID,
			record.PlanID,
			record.StripeSessionID,
			record.StripeCustomerID,
			record.StripeSubscriptionID,
			record.Status,
			sqlmock.AnyArg(),
		).
		WillReturnError(dbErr)

	err := repo.SaveCheckoutSession(
		context.Background(),
		record,
	)

	if !errors.Is(err, dbErr) {
		t.Fatalf(
			"expected insert error got %v",
			err,
		)
	}
}

func TestSQLRepository_MarkCheckoutSessionComplete_Success(
	t *testing.T,
) {
	repo, mock := newBillingRepositoryTest(t)

	mock.ExpectExec(
		`(?s)UPDATE billing_checkout_sessions.*status = 'completed'.*WHERE stripe_session_id = \$4`,
	).
		WithArgs(
			"cus_123",
			"sub_123",
			sqlmock.AnyArg(),
			"cs_123",
		).
		WillReturnResult(
			sqlmock.NewResult(0, 1),
		)

	completed, err := repo.MarkCheckoutSessionComplete(
		context.Background(),
		"cs_123",
		"cus_123",
		"sub_123",
	)

	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	if !completed {
		t.Fatal("expected checkout session to be marked complete")
	}

}

func TestSQLRepository_MarkCheckoutSessionComplete_Duplicate(t *testing.T) {
	repo, mock := newBillingRepositoryTest(t)

	mock.ExpectExec(
		`(?s)UPDATE billing_checkout_sessions.*status = 'completed'.*WHERE stripe_session_id = \$4`,
	).
		WithArgs(
			"cus_123",
			"sub_123",
			sqlmock.AnyArg(),
			"cs_123",
		).
		WillReturnResult(sqlmock.NewResult(0, 0))

	mock.ExpectQuery(
		`(?s)SELECT.*status.*stripe_customer_id.*stripe_subscription_id.*FROM billing_checkout_sessions`,
	).
		WithArgs("cs_123").
		WillReturnRows(
			sqlmock.NewRows(
				[]string{
					"status",
					"stripe_customer_id",
					"stripe_subscription_id",
				},
			).AddRow(
				"completed",
				"cus_123",
				"sub_123",
			),
		)

	completed, err := repo.MarkCheckoutSessionComplete(
		context.Background(),
		"cs_123",
		"cus_123",
		"sub_123",
	)

	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	if completed {
		t.Fatal("expected duplicate checkout to return false")
	}
}

func TestSQLRepository_MarkCheckoutSessionComplete_MismatchedIDs(t *testing.T) {
	tests := []struct {
		name                 string
		storedCustomerID     string
		storedSubscriptionID string
	}{
		{
			name:                 "different customer",
			storedCustomerID:     "cus_other",
			storedSubscriptionID: "sub_123",
		},
		{
			name:                 "different subscription",
			storedCustomerID:     "cus_123",
			storedSubscriptionID: "sub_other",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			repo, mock := newBillingRepositoryTest(t)

			mock.ExpectExec(
				`(?s)UPDATE billing_checkout_sessions.*WHERE stripe_session_id = \$4`,
			).
				WithArgs(
					"cus_123",
					"sub_123",
					sqlmock.AnyArg(),
					"cs_123",
				).
				WillReturnResult(sqlmock.NewResult(0, 0))

			mock.ExpectQuery(
				`(?s)SELECT.*status.*stripe_customer_id.*stripe_subscription_id.*FROM billing_checkout_sessions`,
			).
				WithArgs("cs_123").
				WillReturnRows(
					sqlmock.NewRows([]string{
						"status",
						"stripe_customer_id",
						"stripe_subscription_id",
					}).AddRow(
						"completed",
						tt.storedCustomerID,
						tt.storedSubscriptionID,
					),
				)

			completed, err := repo.MarkCheckoutSessionComplete(
				context.Background(),
				"cs_123",
				"cus_123",
				"sub_123",
			)

			if !errors.Is(err, ErrInvalidInput) {
				t.Fatalf("expected ErrInvalidInput, got %v", err)
			}

			if completed {
				t.Fatal("mismatched checkout must not be completed")
			}
		})
	}
}

func TestSQLRepository_MarkCheckoutSessionComplete_NotFound(
	t *testing.T,
) {
	repo, mock := newBillingRepositoryTest(t)

	mock.ExpectExec(
		`(?s)UPDATE billing_checkout_sessions.*status = 'completed'.*WHERE stripe_session_id = \$4`,
	).
		WithArgs(
			"cus_123",
			"sub_123",
			sqlmock.AnyArg(),
			"cs_missing_123",
		).
		WillReturnResult(
			sqlmock.NewResult(0, 0),
		)

	mock.ExpectQuery(
		`(?s)SELECT status.*FROM billing_checkout_sessions.*WHERE stripe_session_id = \$1`,
	).
		WithArgs("cs_missing_123").
		WillReturnError(sql.ErrNoRows)

	completed, err := repo.MarkCheckoutSessionComplete(
		context.Background(),
		"cs_missing_123",
		"cus_123",
		"sub_123",
	)

	if !errors.Is(err, ErrCheckoutSessionNotFound) {
		t.Fatalf(
			"expected ErrCheckoutSessionNotFound got %v",
			err,
		)
	}

	if completed {
		t.Fatal("missing checkout must return false")
	}
}

func TestSQLRepository_MarkCheckoutSessionComplete_Error(
	t *testing.T,
) {
	repo, mock := newBillingRepositoryTest(t)

	dbErr := errors.New("update failed")

	mock.ExpectExec(
		`(?s)UPDATE billing_checkout_sessions`,
	).
		WithArgs(
			"cus_123",
			"sub_123",
			sqlmock.AnyArg(),
			"cs_123",
		).
		WillReturnError(dbErr)

	_, err := repo.MarkCheckoutSessionComplete(
		context.Background(),
		"cs_123",
		"cus_123",
		"sub_123",
	)

	if !errors.Is(err, dbErr) {
		t.Fatalf(
			"expected update error got %v",
			err,
		)
	}
}

func TestSQLRepository_ActivateUserSubscription_UpdateSuccess(t *testing.T) {
	repo, mock := newBillingRepositoryTest(t)

	start := time.Date(2026, 9, 1, 12, 0, 0, 0, time.UTC)
	end := start.AddDate(0, 1, 0)

	mock.ExpectBegin()

	mock.ExpectQuery(
		"SELECT id FROM users WHERE id = \\$1 FOR UPDATE",
	).
		WithArgs(uint(5)).
		WillReturnRows(
			sqlmock.NewRows([]string{"id"}).AddRow(5),
		)

	mock.ExpectExec(
		`(?s)INSERT INTO user_subscriptions.*ON CONFLICT \(user_id\).*DO UPDATE`,
	).
		WithArgs(
			uint(5),
			uint(2),
			"sub_123",
			start,
			end,
			sqlmock.AnyArg(),
		).
		WillReturnResult(sqlmock.NewResult(0, 1))

	mock.ExpectCommit()

	err := repo.ActivateUserSubscription(
		context.Background(),
		5,
		2,
		"sub_123",
		start,
		end,
	)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
}

func TestSQLRepository_ActivateUserSubscription_UpdateError(t *testing.T) {
	repo, mock := newBillingRepositoryTest(t)

	start := time.Date(2026, 9, 1, 12, 0, 0, 0, time.UTC)
	end := start.AddDate(0, 1, 0)

	dbErr := errors.New("upsert failed")

	mock.ExpectBegin()

	mock.ExpectQuery(
		"SELECT id FROM users WHERE id = \\$1 FOR UPDATE",
	).
		WithArgs(uint(5)).
		WillReturnRows(
			sqlmock.NewRows([]string{"id"}).AddRow(5),
		)

	mock.ExpectExec(
		`(?s)INSERT INTO user_subscriptions.*ON CONFLICT`,
	).
		WithArgs(
			uint(5),
			uint(2),
			"sub_123",
			start,
			end,
			sqlmock.AnyArg(),
		).
		WillReturnError(dbErr)

	err := repo.ActivateUserSubscription(
		context.Background(),
		5,
		2,
		"sub_123",
		start,
		end,
	)
	if !errors.Is(err, dbErr) {
		t.Fatalf("expected database error, got %v", err)
	}
}

func TestSQLRepository_ActivateUserSubscription_InsertFallback(t *testing.T) {
	repo, mock := newBillingRepositoryTest(t)

	start := time.Date(2026, 9, 1, 12, 0, 0, 0, time.UTC)
	end := start.AddDate(0, 1, 0)

	mock.ExpectBegin()

	mock.ExpectQuery(
		"SELECT id FROM users WHERE id = \\$1 FOR UPDATE",
	).
		WithArgs(uint(5)).
		WillReturnRows(
			sqlmock.NewRows([]string{"id"}).AddRow(5),
		)

	mock.ExpectExec(
		`(?s)INSERT INTO user_subscriptions.*ON CONFLICT`,
	).
		WithArgs(
			uint(5),
			uint(2),
			"sub_123",
			start,
			end,
			sqlmock.AnyArg(),
		).
		WillReturnResult(sqlmock.NewResult(1, 1))

	mock.ExpectCommit()

	err := repo.ActivateUserSubscription(
		context.Background(),
		5,
		2,
		"sub_123",
		start,
		end,
	)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
}

func TestSQLRepository_ActivateUserSubscription_ConflictRejected(t *testing.T) {
	repo, mock := newBillingRepositoryTest(t)

	start := time.Date(2026, 9, 1, 12, 0, 0, 0, time.UTC)
	end := start.AddDate(0, 1, 0)

	mock.ExpectBegin()

	mock.ExpectQuery(
		"SELECT id FROM users WHERE id = \\$1 FOR UPDATE",
	).
		WithArgs(uint(5)).
		WillReturnRows(
			sqlmock.NewRows([]string{"id"}).AddRow(5),
		)

	mock.ExpectExec(
		`(?s)INSERT INTO user_subscriptions.*ON CONFLICT`,
	).
		WithArgs(
			uint(5),
			uint(2),
			"sub_123",
			start,
			end,
			sqlmock.AnyArg(),
		).
		WillReturnResult(sqlmock.NewResult(0, 0))

	err := repo.ActivateUserSubscription(
		context.Background(),
		5,
		2,
		"sub_123",
		start,
		end,
	)
	if !errors.Is(err, ErrSubscriptionNotFound) {
		t.Fatalf("expected conflict rejection, got %v", err)
	}
}

func TestSQLRepository_ActivateUserSubscription_InvalidPeriod(t *testing.T) {
	repo, _ := newBillingRepositoryTest(t)

	start := time.Date(2026, 9, 1, 12, 0, 0, 0, time.UTC)

	err := repo.ActivateUserSubscription(
		context.Background(),
		5,
		2,
		"sub_123",
		start,
		start,
	)
	if !errors.Is(err, ErrInvalidInput) {
		t.Fatalf("expected invalid input, got %v", err)
	}
}

func TestSQLRepository_ActivateUserSubscription_ResubscribeAfterCancellation(
	t *testing.T,
) {
	repo, mock := newBillingRepositoryTest(t)

	start := time.Date(2026, 11, 15, 12, 0, 0, 0, time.UTC)
	end := start.AddDate(0, 1, 0)

	mock.ExpectBegin()

	mock.ExpectQuery(
		"SELECT id FROM users WHERE id = \\$1 FOR UPDATE",
	).
		WithArgs(uint(19)).
		WillReturnRows(
			sqlmock.NewRows([]string{"id"}).AddRow(19),
		)

	mock.ExpectExec(
		`(?s)INSERT INTO user_subscriptions.*ON CONFLICT \(user_id\).*DO UPDATE.*IS DISTINCT FROM.*status IN.*'cancelled'`,
	).
		WithArgs(
			uint(19),
			uint(13),
			"sub_new_456",
			start,
			end,
			sqlmock.AnyArg(),
		).
		WillReturnResult(sqlmock.NewResult(0, 1))
	mock.ExpectCommit()

	err := repo.ActivateUserSubscription(
		context.Background(),
		19,
		13,
		"sub_new_456",
		start,
		end,
	)
	if err != nil {
		t.Fatalf("expected resubscription to succeed, got %v", err)
	}

	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatal(err)
	}
}

func TestSQLRepository_ActivateUserSubscription_ActiveSubscriptionConflict(
	t *testing.T,
) {
	repo, mock := newBillingRepositoryTest(t)

	start := time.Date(2026, 11, 15, 12, 0, 0, 0, time.UTC)
	end := start.AddDate(0, 1, 0)

	mock.ExpectBegin()

	mock.ExpectQuery(
		"SELECT id FROM users WHERE id = \\$1 FOR UPDATE",
	).
		WithArgs(uint(19)).
		WillReturnRows(
			sqlmock.NewRows([]string{"id"}).AddRow(19),
		)

	mock.ExpectExec(
		`(?s)INSERT INTO user_subscriptions.*ON CONFLICT \(user_id\)`,
	).
		WithArgs(
			uint(19),
			uint(13),
			"sub_different_789",
			start,
			end,
			sqlmock.AnyArg(),
		).
		WillReturnResult(sqlmock.NewResult(0, 0))

	err := repo.ActivateUserSubscription(
		context.Background(),
		19,
		13,
		"sub_different_789",
		start,
		end,
	)

	if !errors.Is(err, ErrSubscriptionNotFound) {
		t.Fatalf(
			"expected ErrSubscriptionNotFound for conflicting subscription, got %v",
			err,
		)
	}

	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatal(err)
	}
}

func TestSQLRepository_ActivateUserSubscription_StalePeriodRejected(
	t *testing.T,
) {
	repo, mock := newBillingRepositoryTest(t)

	start := time.Date(2026, 9, 1, 12, 0, 0, 0, time.UTC)
	end := start.AddDate(0, 1, 0)

	mock.ExpectBegin()

	mock.ExpectQuery(
		"SELECT id FROM users WHERE id = \\$1 FOR UPDATE",
	).
		WithArgs(uint(19)).
		WillReturnRows(
			sqlmock.NewRows([]string{"id"}).AddRow(19),
		)

	mock.ExpectExec(
		`(?s)INSERT INTO user_subscriptions.*ON CONFLICT \(user_id\)`,
	).
		WithArgs(
			uint(19),
			uint(13),
			"sub_old_123",
			start,
			end,
			sqlmock.AnyArg(),
		).
		WillReturnResult(sqlmock.NewResult(0, 0))

	err := repo.ActivateUserSubscription(
		context.Background(),
		19,
		13,
		"sub_old_123",
		start,
		end,
	)

	if !errors.Is(err, ErrSubscriptionNotFound) {
		t.Fatalf(
			"expected stale period to be rejected, got %v",
			err,
		)
	}

	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatal(err)
	}
}

func TestSQLRepository_ActivateUserSubscription_CancelledReplayRejected(
	t *testing.T,
) {
	repo, mock := newBillingRepositoryTest(t)

	start := time.Date(2026, 10, 11, 12, 0, 0, 0, time.UTC)
	end := start.AddDate(0, 1, 0)

	mock.ExpectBegin()

	mock.ExpectQuery(
		"SELECT id FROM users WHERE id = \\$1 FOR UPDATE",
	).
		WithArgs(uint(19)).
		WillReturnRows(
			sqlmock.NewRows([]string{"id"}).AddRow(19),
		)

	mock.ExpectExec(
		`(?s)INSERT INTO user_subscriptions.*ON CONFLICT \(user_id\).*user_subscriptions.status = 'active'`,
	).
		WithArgs(
			uint(19),
			uint(13),
			"sub_old_123",
			start,
			end,
			sqlmock.AnyArg(),
		).
		WillReturnResult(sqlmock.NewResult(0, 0))

	err := repo.ActivateUserSubscription(
		context.Background(),
		19,
		13,
		"sub_old_123",
		start,
		end,
	)

	if !errors.Is(err, ErrSubscriptionNotFound) {
		t.Fatalf(
			"expected cancelled replay rejection, got %v",
			err,
		)
	}

	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatal(err)
	}
}

func TestSQLRepository_ReplaceUserSubscriptionFromCheckout_Success(
	t *testing.T,
) {
	repo, mock := newBillingRepositoryTest(t)

	start := time.Date(
		2026,
		10,
		13,
		12,
		0,
		0,
		0,
		time.UTC,
	)

	end := start.AddDate(1, 0, 0)
	mock.ExpectBegin()

	mock.ExpectQuery(
		"SELECT id FROM users WHERE id = \\$1 FOR UPDATE",
	).
		WithArgs(uint(19)).
		WillReturnRows(
			sqlmock.NewRows([]string{"id"}).AddRow(19),
		)

	mock.ExpectExec(
		`(?s)INSERT INTO user_subscriptions.*ON CONFLICT \(user_id\).*DO UPDATE SET.*plan_id = CASE.*WHEN user_subscriptions.stripe_subscription_id = EXCLUDED.stripe_subscription_id.*THEN user_subscriptions.plan_id.*ELSE EXCLUDED.plan_id.*END.*status = CASE.*WHEN user_subscriptions.stripe_subscription_id = EXCLUDED.stripe_subscription_id.*THEN user_subscriptions.status.*ELSE 'active'.*END.*stripe_subscription_id = EXCLUDED.stripe_subscription_id`,
	).
		WithArgs(
			uint(19),
			uint(13),
			"sub_annual_456",
			start,
			end,
			sqlmock.AnyArg(),
		).
		WillReturnResult(
			sqlmock.NewResult(1, 1),
		)

	mock.ExpectCommit()

	err := repo.ReplaceUserSubscriptionFromCheckout(
		context.Background(),
		19,
		13,
		"sub_annual_456",
		start,
		end,
	)

	if err != nil {
		t.Fatalf(
			"expected checkout replacement to succeed, got %v",
			err,
		)
	}

	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatal(err)
	}
}

func TestSQLRepository_ReplaceUserSubscriptionFromCheckout_InvalidInput(
	t *testing.T,
) {
	repo, _ := newBillingRepositoryTest(t)

	start := time.Date(
		2026,
		10,
		13,
		12,
		0,
		0,
		0,
		time.UTC,
	)

	end := start.AddDate(1, 0, 0)

	tests := []struct {
		name           string
		userID         uint
		planID         uint
		subscriptionID string
		start          time.Time
		end            time.Time
	}{
		{
			name:           "missing user",
			userID:         0,
			planID:         13,
			subscriptionID: "sub_123",
			start:          start,
			end:            end,
		},
		{
			name:           "missing plan",
			userID:         19,
			planID:         0,
			subscriptionID: "sub_123",
			start:          start,
			end:            end,
		},
		{
			name:           "missing subscription",
			userID:         19,
			planID:         13,
			subscriptionID: "",
			start:          start,
			end:            end,
		},
		{
			name:           "invalid period",
			userID:         19,
			planID:         13,
			subscriptionID: "sub_123",
			start:          start,
			end:            start,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			err := repo.ReplaceUserSubscriptionFromCheckout(
				context.Background(),
				tt.userID,
				tt.planID,
				tt.subscriptionID,
				tt.start,
				tt.end,
			)

			if !errors.Is(err, ErrInvalidInput) {
				t.Fatalf(
					"expected ErrInvalidInput, got %v",
					err,
				)
			}
		})
	}
}

func TestSQLRepository_ReplaceUserSubscriptionFromCheckout_DatabaseError(
	t *testing.T,
) {
	repo, mock := newBillingRepositoryTest(t)

	start := time.Date(
		2026,
		10,
		13,
		12,
		0,
		0,
		0,
		time.UTC,
	)

	end := start.AddDate(1, 0, 0)

	dbErr := errors.New("database failed")

	mock.ExpectBegin()

	mock.ExpectQuery(
		"SELECT id FROM users WHERE id = \\$1 FOR UPDATE",
	).
		WithArgs(uint(19)).
		WillReturnRows(
			sqlmock.NewRows([]string{"id"}).AddRow(19),
		)

	mock.ExpectExec(
		`(?s)INSERT INTO user_subscriptions.*ON CONFLICT \(user_id\)`,
	).
		WithArgs(
			uint(19),
			uint(13),
			"sub_annual_456",
			start,
			end,
			sqlmock.AnyArg(),
		).
		WillReturnError(dbErr)

	mock.ExpectRollback()

	err := repo.ReplaceUserSubscriptionFromCheckout(
		context.Background(),
		19,
		13,
		"sub_annual_456",
		start,
		end,
	)

	if !errors.Is(err, dbErr) {
		t.Fatalf(
			"expected database error, got %v",
			err,
		)
	}

	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatal(err)
	}
}

func TestSQLRepository_UpdateUserSubscriptionStatusByCustomer_Success(
	t *testing.T,
) {
	repo, mock := newBillingRepositoryTest(t)

	mock.ExpectBegin()

	mock.ExpectQuery(
		`(?s)SELECT user_id FROM billing_customers`,
	).
		WithArgs("cus_123").
		WillReturnRows(
			sqlmock.NewRows([]string{"user_id"}).AddRow(19),
		)

	mock.ExpectQuery(
		"SELECT id FROM users WHERE id = \\$1 FOR UPDATE",
	).
		WithArgs(uint(19)).
		WillReturnRows(
			sqlmock.NewRows([]string{"id"}).AddRow(19),
		)

	mock.ExpectExec(
		`(?s)UPDATE user_subscriptions.*WHERE user_id = \$3.*billing_customers`,
	).
		WithArgs(
			"cancelled",
			sqlmock.AnyArg(),
			uint(19),
			"cus_123",
		).
		WillReturnResult(
			sqlmock.NewResult(0, 1),
		)
	mock.ExpectCommit()

	err := repo.UpdateUserSubscriptionStatusByCustomer(
		context.Background(),
		"cus_123",
		"cancelled",
	)

	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
}

func TestSQLRepository_UpdateUserSubscriptionStatusByCustomer_Error(
	t *testing.T,
) {
	repo, mock := newBillingRepositoryTest(t)

	dbErr := errors.New("update failed")

	mock.ExpectBegin()

	mock.ExpectQuery(
		`(?s)SELECT user_id FROM billing_customers`,
	).
		WithArgs("cus_123").
		WillReturnRows(
			sqlmock.NewRows([]string{"user_id"}).AddRow(19),
		)

	mock.ExpectQuery(
		"SELECT id FROM users WHERE id = \\$1 FOR UPDATE",
	).
		WithArgs(uint(19)).
		WillReturnRows(
			sqlmock.NewRows([]string{"id"}).AddRow(19),
		)

	mock.ExpectExec(
		`(?s)UPDATE user_subscriptions.*WHERE user_id = \$3.*billing_customers`,
	).
		WithArgs(
			"cancelled",
			sqlmock.AnyArg(),
			uint(19),
			"cus_123",
		).
		WillReturnError(dbErr)

	err := repo.UpdateUserSubscriptionStatusByCustomer(
		context.Background(),
		"cus_123",
		"cancelled",
	)

	if !errors.Is(err, dbErr) {
		t.Fatalf(
			"expected update error got %v",
			err,
		)
	}
}

func TestSQLRepository_UpdateUserSubscriptionStatusByCustomer_UnknownCustomer(
	t *testing.T,
) {
	repo, mock := newBillingRepositoryTest(t)

	mock.ExpectBegin()

	mock.ExpectQuery(
		`(?s)SELECT user_id FROM billing_customers`,
	).
		WithArgs("cus_unknown").
		WillReturnRows(
			sqlmock.NewRows([]string{"user_id"}),
		)

	mock.ExpectCommit()

	err := repo.UpdateUserSubscriptionStatusByCustomer(
		context.Background(),
		"cus_unknown",
		"cancelled",
	)

	if err != nil {
		t.Fatalf("expected nil for unknown customer, got %v", err)
	}

	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatal(err)
	}
}

func promoColumns() []string {
	return []string{
		"id",
		"code",
		"description",
		"discount_type",
		"percentage_off",
		"fixed_amount_pence",
		"free_months",
		"max_uses",
		"times_used",
		"user_type",
		"plan_id",
		"starts_at",
		"expires_at",
		"is_active",
		"created_at",
		"updated_at",
	}
}

func TestSQLRepository_GetPromoCode_Success(t *testing.T) {
	repo, mock := newBillingRepositoryTest(t)

	now := time.Now()
	startsAt := now.Add(-time.Hour)
	expiresAt := now.Add(time.Hour)

	mock.ExpectQuery(
		`(?s)SELECT.*FROM promo_codes.*WHERE code = \$1`,
	).
		WithArgs("SAVE20").
		WillReturnRows(
			sqlmock.NewRows(
				promoColumns(),
			).AddRow(
				1,
				"SAVE20",
				"20 percent off",
				"percentage",
				20,
				0,
				0,
				100,
				5,
				"cleaner",
				2,
				startsAt,
				expiresAt,
				true,
				now,
				now,
			),
		)

	promo, err := repo.GetPromoCode(
		context.Background(),
		"SAVE20",
	)

	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	if promo.PlanID == nil ||
		*promo.PlanID != 2 {
		t.Fatal("expected plan ID 2")
	}

	if promo.StartsAt == nil {
		t.Fatal("expected StartsAt")
	}

	if promo.ExpiresAt == nil {
		t.Fatal("expected ExpiresAt")
	}
}

func TestSQLRepository_GetPromoCode_NullOptionalFields(
	t *testing.T,
) {
	repo, mock := newBillingRepositoryTest(t)

	now := time.Now()

	mock.ExpectQuery(
		`(?s)SELECT.*FROM promo_codes.*WHERE code = \$1`,
	).
		WithArgs("GENERAL").
		WillReturnRows(
			sqlmock.NewRows(
				promoColumns(),
			).AddRow(
				1,
				"GENERAL",
				"",
				"percentage",
				10,
				0,
				0,
				0,
				0,
				"",
				nil,
				nil,
				nil,
				true,
				now,
				now,
			),
		)

	promo, err := repo.GetPromoCode(
		context.Background(),
		"GENERAL",
	)

	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	if promo.PlanID != nil {
		t.Fatal("expected nil PlanID")
	}

	if promo.StartsAt != nil {
		t.Fatal("expected nil StartsAt")
	}

	if promo.ExpiresAt != nil {
		t.Fatal("expected nil ExpiresAt")
	}
}

func TestSQLRepository_GetPromoCode_NotFound(t *testing.T) {
	repo, mock := newBillingRepositoryTest(t)

	mock.ExpectQuery(
		`(?s)SELECT.*FROM promo_codes.*WHERE code = \$1`,
	).
		WithArgs("NOPE").
		WillReturnError(sql.ErrNoRows)

	_, err := repo.GetPromoCode(
		context.Background(),
		"NOPE",
	)

	if !errors.Is(err, ErrPromoCodeNotFound) {
		t.Fatalf(
			"expected ErrPromoCodeNotFound got %v",
			err,
		)
	}
}

func TestSQLRepository_GetPromoCode_Error(t *testing.T) {
	repo, mock := newBillingRepositoryTest(t)

	dbErr := errors.New("database failed")

	mock.ExpectQuery(
		`(?s)SELECT.*FROM promo_codes.*WHERE code = \$1`,
	).
		WithArgs("SAVE20").
		WillReturnError(dbErr)

	_, err := repo.GetPromoCode(
		context.Background(),
		"SAVE20",
	)

	if !errors.Is(err, dbErr) {
		t.Fatalf(
			"expected database error got %v",
			err,
		)
	}
}

func TestSQLRepository_IncrementPromoUse_Success(
	t *testing.T,
) {
	repo, mock := newBillingRepositoryTest(t)

	mock.ExpectExec(
		`(?s)UPDATE promo_codes.*times_used = times_used \+ 1.*WHERE code = \$2`,
	).
		WithArgs(
			sqlmock.AnyArg(),
			"SAVE20",
		).
		WillReturnResult(
			sqlmock.NewResult(0, 1),
		)

	err := repo.IncrementPromoUse(
		context.Background(),
		"SAVE20",
	)

	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
}

func TestSQLRepository_IncrementPromoUse_Error(
	t *testing.T,
) {
	repo, mock := newBillingRepositoryTest(t)

	dbErr := errors.New("update failed")

	mock.ExpectExec(
		`(?s)UPDATE promo_codes`,
	).
		WithArgs(
			sqlmock.AnyArg(),
			"SAVE20",
		).
		WillReturnError(dbErr)

	err := repo.IncrementPromoUse(
		context.Background(),
		"SAVE20",
	)

	if !errors.Is(err, dbErr) {
		t.Fatalf(
			"expected update error got %v",
			err,
		)
	}
}

func TestSQLRepository_UpdateUserSubscriptionRenewalByCustomer_Success(t *testing.T) {
	db, mock, err := sqlmock.New()
	if err != nil {
		t.Fatalf("failed to create sqlmock: %v", err)
	}
	defer db.Close()

	repo := NewSQLRepository(db)

	periodStart := time.Date(
		2026,
		time.September,
		2,
		12,
		0,
		0,
		0,
		time.UTC,
	)

	periodEnd := time.Date(
		2026,
		time.October,
		2,
		12,
		0,
		0,
		0,
		time.UTC,
	)

	mock.ExpectBegin()

	mock.ExpectQuery(
		`(?s)SELECT user_id FROM billing_customers`,
	).
		WithArgs("cus_123").
		WillReturnRows(
			sqlmock.NewRows([]string{"user_id"}).AddRow(19),
		)

	mock.ExpectQuery(
		"SELECT id FROM users WHERE id = \\$1 FOR UPDATE",
	).
		WithArgs(uint(19)).
		WillReturnRows(
			sqlmock.NewRows([]string{"id"}).AddRow(19),
		)

	mock.ExpectExec(
		`(?s)UPDATE user_subscriptions.*WHERE user_id = \$5.*billing_customers`,
	).
		WithArgs(
			"sub_123",
			periodStart,
			periodEnd,
			sqlmock.AnyArg(),
			uint(19),
			"cus_123",
		).
		WillReturnResult(
			sqlmock.NewResult(0, 1),
		)
	mock.ExpectCommit()

	err = repo.UpdateUserSubscriptionRenewalByCustomer(
		context.Background(),
		"cus_123",
		"sub_123",
		periodStart,
		periodEnd,
	)

	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatalf("unmet expectations: %v", err)
	}
}

func TestSQLRepository_UpdateUserSubscriptionRenewalByCustomer_NotFound(t *testing.T) {
	db, mock, err := sqlmock.New()
	if err != nil {
		t.Fatalf("failed to create sqlmock: %v", err)
	}
	defer db.Close()

	repo := NewSQLRepository(db)

	periodStart := time.Date(
		2026,
		time.September,
		2,
		12,
		0,
		0,
		0,
		time.UTC,
	)

	periodEnd := time.Date(
		2026,
		time.October,
		2,
		12,
		0,
		0,
		0,
		time.UTC,
	)

	mock.ExpectBegin()

	mock.ExpectQuery(
		`(?s)SELECT user_id FROM billing_customers`,
	).
		WithArgs("cus_123").
		WillReturnRows(
			sqlmock.NewRows([]string{"user_id"}).AddRow(19),
		)

	mock.ExpectQuery(
		"SELECT id FROM users WHERE id = \\$1 FOR UPDATE",
	).
		WithArgs(uint(19)).
		WillReturnRows(
			sqlmock.NewRows([]string{"id"}).AddRow(19),
		)

	mock.ExpectExec(
		`(?s)UPDATE user_subscriptions.*WHERE user_id = \$5.*billing_customers`,
	).
		WithArgs(
			"sub_123",
			periodStart,
			periodEnd,
			sqlmock.AnyArg(),
			uint(19),
			"cus_123",
		).
		WillReturnResult(
			sqlmock.NewResult(0, 0),
		)

	err = repo.UpdateUserSubscriptionRenewalByCustomer(
		context.Background(),
		"cus_123",
		"sub_123",
		periodStart,
		periodEnd,
	)

	if !errors.Is(err, ErrSubscriptionNotFound) {
		t.Fatalf(
			"expected ErrSubscriptionNotFound, got %v",
			err,
		)
	}

	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatalf("unmet expectations: %v", err)
	}
}

func TestSQLRepository_UpdateUserSubscriptionRenewalByCustomer_Error(t *testing.T) {
	db, mock, err := sqlmock.New()
	if err != nil {
		t.Fatalf("failed to create sqlmock: %v", err)
	}
	defer db.Close()

	repo := NewSQLRepository(db)

	periodStart := time.Date(
		2026,
		time.September,
		2,
		12,
		0,
		0,
		0,
		time.UTC,
	)

	periodEnd := time.Date(
		2026,
		time.October,
		2,
		12,
		0,
		0,
		0,
		time.UTC,
	)

	mock.ExpectBegin()

	mock.ExpectQuery(
		`(?s)SELECT user_id FROM billing_customers`,
	).
		WithArgs("cus_123").
		WillReturnRows(
			sqlmock.NewRows([]string{"user_id"}).AddRow(19),
		)

	mock.ExpectQuery(
		"SELECT id FROM users WHERE id = \\$1 FOR UPDATE",
	).
		WithArgs(uint(19)).
		WillReturnRows(
			sqlmock.NewRows([]string{"id"}).AddRow(19),
		)

	mock.ExpectExec(
		`(?s)UPDATE user_subscriptions.*WHERE user_id = \$5.*billing_customers`,
	).
		WithArgs(
			"sub_123",
			periodStart,
			periodEnd,
			sqlmock.AnyArg(),
			uint(19),
			"cus_123",
		).
		WillReturnError(
			errors.New("database error"),
		)

	err = repo.UpdateUserSubscriptionRenewalByCustomer(
		context.Background(),
		"cus_123",
		"sub_123",
		periodStart,
		periodEnd,
	)

	if err == nil {
		t.Fatal("expected error")
	}

	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatalf("unmet expectations: %v", err)
	}
}

func TestSQLRepository_MarkCheckoutSessionExpired_Success(t *testing.T) {
	db, mock, err := sqlmock.New()
	if err != nil {
		t.Fatalf("failed to create sqlmock: %v", err)
	}
	defer db.Close()

	repo := NewSQLRepository(db)

	mock.ExpectExec(
		regexp.QuoteMeta(`
		UPDATE billing_checkout_sessions
		SET
			status = 'expired',
			updated_at = $1
		WHERE stripe_session_id = $2
		  AND status <> 'completed'
		  AND status <> 'expired'
	`),
	).
		WithArgs(
			sqlmock.AnyArg(),
			"cs_expired_123",
		).
		WillReturnResult(
			sqlmock.NewResult(0, 1),
		)

	err = repo.MarkCheckoutSessionExpired(
		context.Background(),
		"cs_expired_123",
	)

	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatalf("unmet expectations: %v", err)
	}
}

func TestSQLRepository_MarkCheckoutSessionExpired_AlreadyCompleted_NoOp(t *testing.T) {
	db, mock, err := sqlmock.New()
	if err != nil {
		t.Fatalf("failed to create sqlmock: %v", err)
	}
	defer db.Close()

	repo := NewSQLRepository(db)

	mock.ExpectExec(
		regexp.QuoteMeta(`
		UPDATE billing_checkout_sessions
		SET
			status = 'expired',
			updated_at = $1
		WHERE stripe_session_id = $2
		  AND status <> 'completed'
		  AND status <> 'expired'
	`),
	).
		WithArgs(
			sqlmock.AnyArg(),
			"cs_completed_123",
		).
		WillReturnResult(
			sqlmock.NewResult(0, 0),
		)

	err = repo.MarkCheckoutSessionExpired(
		context.Background(),
		"cs_completed_123",
	)

	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatalf("unmet expectations: %v", err)
	}
}

func TestSQLRepository_MarkCheckoutSessionExpired_Error(t *testing.T) {
	db, mock, err := sqlmock.New()
	if err != nil {
		t.Fatalf("failed to create sqlmock: %v", err)
	}
	defer db.Close()

	repo := NewSQLRepository(db)

	expectedErr := errors.New("database error")

	mock.ExpectExec(
		regexp.QuoteMeta(`
		UPDATE billing_checkout_sessions
		SET
			status = 'expired',
			updated_at = $1
		WHERE stripe_session_id = $2
		  AND status <> 'completed'
		  AND status <> 'expired'
	`),
	).
		WithArgs(
			sqlmock.AnyArg(),
			"cs_expired_123",
		).
		WillReturnError(expectedErr)

	err = repo.MarkCheckoutSessionExpired(
		context.Background(),
		"cs_expired_123",
	)

	if !errors.Is(err, expectedErr) {
		t.Fatalf(
			"expected %v got %v",
			expectedErr,
			err,
		)
	}

	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatalf("unmet expectations: %v", err)
	}
}

func TestSQLRepository_GetCheckoutSessionByStripeSessionID_Success(t *testing.T) {
	repo, mock := newBillingRepositoryTest(t)

	now := time.Date(2026, 10, 11, 12, 0, 0, 0, time.UTC)

	mock.ExpectQuery(
		`(?s)SELECT.*FROM billing_checkout_sessions.*WHERE stripe_session_id = \$1`,
	).
		WithArgs("cs_123").
		WillReturnRows(
			sqlmock.NewRows([]string{
				"id",
				"user_id",
				"plan_id",
				"stripe_session_id",
				"stripe_customer_id",
				"stripe_subscription_id",
				"status",
				"created_at",
				"updated_at",
			}).AddRow(
				1,
				5,
				2,
				"cs_123",
				"cus_123",
				"sub_123",
				"pending",
				now,
				now,
			),
		)

	record, err := repo.GetCheckoutSessionByStripeSessionID(
		context.Background(),
		"cs_123",
	)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	if record == nil || record.UserID != 5 || record.PlanID != 2 {
		t.Fatalf("unexpected checkout record: %+v", record)
	}
}

func TestSQLRepository_GetCheckoutSessionByStripeSessionID_NotFound(t *testing.T) {
	repo, mock := newBillingRepositoryTest(t)

	mock.ExpectQuery(
		`(?s)SELECT.*FROM billing_checkout_sessions.*WHERE stripe_session_id = \$1`,
	).
		WithArgs("cs_missing").
		WillReturnError(sql.ErrNoRows)

	_, err := repo.GetCheckoutSessionByStripeSessionID(
		context.Background(),
		"cs_missing",
	)

	if !errors.Is(err, ErrCheckoutSessionNotFound) {
		t.Fatalf("expected ErrCheckoutSessionNotFound, got %v", err)
	}
}

func TestSQLRepository_UpdateUserSubscriptionRenewalByStripeIDs(t *testing.T) {
	periodStart := time.Date(2026, 10, 1, 0, 0, 0, 0, time.UTC)
	periodEnd := periodStart.AddDate(0, 1, 0)
	laterPeriodEnd := periodEnd.AddDate(0, 1, 0)

	const updateQuery = `UPDATE user_subscriptions
		SET
			status = 'active',
			current_period_start = $1,
			current_period_end = $2,
			updated_at = $3
		WHERE stripe_subscription_id = $4
		  AND status IN ('active', 'past_due', 'trialing')
		  AND user_id = (
			SELECT user_id
			FROM billing_customers
			WHERE stripe_customer_id = $5
			LIMIT 1
		  )
		  AND (
			current_period_end IS NULL
			OR current_period_end <= $2
		  )`

	const lookupQuery = `SELECT current_period_start, current_period_end
		FROM user_subscriptions
		WHERE stripe_subscription_id = $1
		  AND user_id = (
			SELECT user_id
			FROM billing_customers
			WHERE stripe_customer_id = $2
			LIMIT 1
		  )`

	tests := []struct {
		name           string
		subscriptionID string
		end            time.Time
		rowsAffected   int64
		lookupRows     *sqlmock.Rows
		wantErr        error
	}{
		{
			name:           "past due payment recovered",
			subscriptionID: "sub_123",
			end:            periodEnd,
			rowsAffected:   1,
		},
		{
			name:           "active subscription renewed",
			subscriptionID: "sub_123",
			end:            laterPeriodEnd,
			rowsAffected:   1,
		},
		{
			name:           "cancelled subscription rejected",
			subscriptionID: "sub_123",
			end:            periodEnd,
			rowsAffected:   0,
			lookupRows:     sqlmock.NewRows([]string{"current_period_start", "current_period_end"}).AddRow(periodStart, periodEnd),
			wantErr:        ErrSubscriptionNotFound,
		},
		{
			name:           "stale billing period rejected",
			subscriptionID: "sub_123",
			end:            periodEnd,
			rowsAffected:   0,
			lookupRows:     sqlmock.NewRows([]string{"current_period_start", "current_period_end"}).AddRow(periodStart, laterPeriodEnd),
			wantErr:        ErrStaleSubscriptionPeriod,
		},
		{
			name:           "old subscription invoice rejected",
			subscriptionID: "sub_old",
			end:            periodEnd,
			rowsAffected:   0,
			lookupRows:     sqlmock.NewRows([]string{"current_period_start", "current_period_end"}),
			wantErr:        ErrSubscriptionNotFound,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			db, mock, err := sqlmock.New()
			if err != nil {
				t.Fatal(err)
			}
			defer db.Close()

			repo := NewSQLRepository(db)

			mock.ExpectBegin()

			mock.ExpectQuery(
				`(?s)SELECT user_id.*FROM billing_customers`,
			).
				WithArgs("cus_123").
				WillReturnRows(
					sqlmock.NewRows([]string{"user_id"}).AddRow(19),
				)

			mock.ExpectQuery(
				`SELECT id FROM users WHERE id = \$1 FOR UPDATE`,
			).
				WithArgs(uint(19)).
				WillReturnRows(
					sqlmock.NewRows([]string{"id"}).AddRow(19),
				)

			mock.ExpectExec(
				`(?s)UPDATE user_subscriptions.*status = 'active'.*WHERE stripe_subscription_id = \$4`,
			).
				WithArgs(
					periodStart,
					tt.end,
					sqlmock.AnyArg(),
					tt.subscriptionID,
					uint(19),
					"cus_123",
				).
				WillReturnResult(
					sqlmock.NewResult(0, tt.rowsAffected),
				)

			if tt.rowsAffected == 0 {
				rows := sqlmock.NewRows(
					[]string{"current_period_start", "current_period_end"},
				)

				if tt.lookupRows != nil {
					rows = tt.lookupRows
				}

				mock.ExpectQuery(
					`(?s)SELECT current_period_start, current_period_end.*FROM user_subscriptions`,
				).
					WithArgs(
						tt.subscriptionID,
						uint(19),
						"cus_123",
					).
					WillReturnRows(rows)

				mock.ExpectRollback()
			} else {
				mock.ExpectCommit()
			}

			err = repo.UpdateUserSubscriptionRenewalByStripeIDs(
				context.Background(),
				"cus_123",
				tt.subscriptionID,
				periodStart,
				tt.end,
			)

			if tt.wantErr != nil {
				if !errors.Is(err, tt.wantErr) {
					t.Fatalf(
						"expected %v, got %v",
						tt.wantErr,
						err,
					)
				}
			} else if err != nil {
				t.Fatalf("unexpected error: %v", err)
			}

			if err := mock.ExpectationsWereMet(); err != nil {
				t.Fatalf("unmet SQL expectations: %v", err)
			}
		})
	}
}

func TestSQLRepository_UpdateUserSubscriptionPlanByStripeIDs_Success(t *testing.T) {
	repo, mock := newBillingRepositoryTest(t)

	mock.ExpectBegin()

	mock.ExpectQuery(
		`(?s)SELECT user_id.*FROM billing_customers`,
	).
		WithArgs("cus_123").
		WillReturnRows(
			sqlmock.NewRows([]string{"user_id"}).AddRow(19),
		)

	mock.ExpectQuery(
		`SELECT id FROM users WHERE id = \$1 FOR UPDATE`,
	).
		WithArgs(uint(19)).
		WillReturnRows(
			sqlmock.NewRows([]string{"id"}).AddRow(19),
		)

	mock.ExpectExec(
		`(?s)UPDATE user_subscriptions.*plan_id = \$1.*WHERE stripe_subscription_id = \$3`,
	).
		WithArgs(
			uint(25),
			sqlmock.AnyArg(),
			"sub_123",
			uint(19),
			"cus_123",
		).
		WillReturnResult(sqlmock.NewResult(0, 1))

	mock.ExpectCommit()

	err := repo.UpdateUserSubscriptionPlanByStripeIDs(
		context.Background(),
		"cus_123",
		"sub_123",
		uint(25),
	)

	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatalf("unmet SQL expectations: %v", err)
	}
}

func TestSQLRepository_UpdateUserSubscriptionStatusByStripeIDs_Success(t *testing.T) {
	repo, mock := newBillingRepositoryTest(t)

	mock.ExpectBegin()

	mock.ExpectQuery(
		`(?s)SELECT user_id.*FROM billing_customers`,
	).
		WithArgs("cus_123").
		WillReturnRows(
			sqlmock.NewRows([]string{"user_id"}).AddRow(19),
		)

	mock.ExpectQuery(
		`SELECT id FROM users WHERE id = \$1 FOR UPDATE`,
	).
		WithArgs(uint(19)).
		WillReturnRows(
			sqlmock.NewRows([]string{"id"}).AddRow(19),
		)

	mock.ExpectExec(
		`(?s)UPDATE user_subscriptions.*status = \$1.*cancel_at = CASE.*WHEN.*IN \('cancelled', 'canceled'\).*THEN NULL.*ELSE cancel_at.*END.*WHERE stripe_subscription_id = \$3`,
	).
		WithArgs(
			"past_due",
			sqlmock.AnyArg(),
			"sub_123",
			uint(19),
			"cus_123",
		).
		WillReturnResult(sqlmock.NewResult(0, 1))

	mock.ExpectCommit()

	err := repo.UpdateUserSubscriptionStatusByStripeIDs(
		context.Background(),
		"cus_123",
		"sub_123",
		"past_due",
	)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatalf("unmet SQL expectations: %v", err)
	}
}

func TestSQLRepository_UpdateUserSubscriptionPlanByStripeIDs_NotFound(t *testing.T) {
	repo, mock := newBillingRepositoryTest(t)

	mock.ExpectBegin()

	mock.ExpectQuery(
		`(?s)SELECT user_id.*FROM billing_customers`,
	).
		WithArgs("cus_123").
		WillReturnRows(
			sqlmock.NewRows([]string{"user_id"}).AddRow(19),
		)

	mock.ExpectQuery(
		`SELECT id FROM users WHERE id = \$1 FOR UPDATE`,
	).
		WithArgs(uint(19)).
		WillReturnRows(
			sqlmock.NewRows([]string{"id"}).AddRow(19),
		)

	mock.ExpectExec(
		`(?s)UPDATE user_subscriptions.*plan_id = \$1.*WHERE stripe_subscription_id = \$3`,
	).
		WithArgs(
			uint(25),
			sqlmock.AnyArg(),
			"sub_missing",
			uint(19),
			"cus_123",
		).
		WillReturnResult(sqlmock.NewResult(0, 0))

	mock.ExpectRollback()

	err := repo.UpdateUserSubscriptionPlanByStripeIDs(
		context.Background(),
		"cus_123",
		"sub_missing",
		uint(25),
	)

	if !errors.Is(err, ErrSubscriptionNotFound) {
		t.Fatalf("expected ErrSubscriptionNotFound, got %v", err)
	}

	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatalf("unmet SQL expectations: %v", err)
	}
}

func TestSQLRepository_UpdateUserSubscriptionPlanByStripeIDs_Error(t *testing.T) {
	repo, mock := newBillingRepositoryTest(t)

	dbErr := errors.New("database error")

	mock.ExpectBegin()

	mock.ExpectQuery(
		`(?s)SELECT user_id.*FROM billing_customers`,
	).
		WithArgs("cus_123").
		WillReturnRows(
			sqlmock.NewRows([]string{"user_id"}).AddRow(19),
		)

	mock.ExpectQuery(
		`SELECT id FROM users WHERE id = \$1 FOR UPDATE`,
	).
		WithArgs(uint(19)).
		WillReturnRows(
			sqlmock.NewRows([]string{"id"}).AddRow(19),
		)

	mock.ExpectExec(
		`(?s)UPDATE user_subscriptions.*plan_id = \$1.*WHERE stripe_subscription_id = \$3`,
	).
		WithArgs(
			uint(25),
			sqlmock.AnyArg(),
			"sub_123",
			uint(19),
			"cus_123",
		).
		WillReturnError(dbErr)

	mock.ExpectRollback()

	err := repo.UpdateUserSubscriptionPlanByStripeIDs(
		context.Background(),
		"cus_123",
		"sub_123",
		uint(25),
	)

	if !errors.Is(err, dbErr) {
		t.Fatalf("expected database error, got %v", err)
	}

	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatalf("unmet SQL expectations: %v", err)
	}
}

func TestSQLRepository_UpdateUserSubscriptionStatusByStripeIDs_NotFound(t *testing.T) {
	repo, mock := newBillingRepositoryTest(t)

	mock.ExpectBegin()

	mock.ExpectQuery(
		`(?s)SELECT user_id.*FROM billing_customers`,
	).
		WithArgs("cus_123").
		WillReturnRows(
			sqlmock.NewRows([]string{"user_id"}).AddRow(19),
		)

	mock.ExpectQuery(
		`SELECT id FROM users WHERE id = \$1 FOR UPDATE`,
	).
		WithArgs(uint(19)).
		WillReturnRows(
			sqlmock.NewRows([]string{"id"}).AddRow(19),
		)

	mock.ExpectExec(
		`(?s)UPDATE user_subscriptions.*status = \$1.*cancel_at = CASE.*WHEN.*IN \('cancelled', 'canceled'\).*THEN NULL.*ELSE cancel_at.*END.*WHERE stripe_subscription_id = \$3`,
	).
		WithArgs(
			"past_due",
			sqlmock.AnyArg(),
			"sub_missing",
			uint(19),
			"cus_123",
		).
		WillReturnResult(sqlmock.NewResult(0, 0))

	mock.ExpectRollback()

	err := repo.UpdateUserSubscriptionStatusByStripeIDs(
		context.Background(),
		"cus_123",
		"sub_missing",
		"past_due",
	)

	if !errors.Is(err, ErrSubscriptionNotFound) {
		t.Fatalf("expected ErrSubscriptionNotFound, got %v", err)
	}

	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatalf("unmet SQL expectations: %v", err)
	}
}

func TestSQLRepository_UpdateUserSubscriptionStatusByStripeIDs_Error(t *testing.T) {
	repo, mock := newBillingRepositoryTest(t)

	dbErr := errors.New("database error")

	mock.ExpectBegin()

	mock.ExpectQuery(
		`(?s)SELECT user_id.*FROM billing_customers`,
	).
		WithArgs("cus_123").
		WillReturnRows(
			sqlmock.NewRows([]string{"user_id"}).AddRow(19),
		)

	mock.ExpectQuery(
		`SELECT id FROM users WHERE id = \$1 FOR UPDATE`,
	).
		WithArgs(uint(19)).
		WillReturnRows(
			sqlmock.NewRows([]string{"id"}).AddRow(19),
		)

	mock.ExpectExec(
		`(?s)UPDATE user_subscriptions.*status = \$1.*cancel_at = CASE.*WHEN.*IN \('cancelled', 'canceled'\).*THEN NULL.*ELSE cancel_at.*END.*WHERE stripe_subscription_id = \$3`,
	).
		WithArgs(
			"past_due",
			sqlmock.AnyArg(),
			"sub_123",
			uint(19),
			"cus_123",
		).
		WillReturnError(dbErr)

	mock.ExpectRollback()

	err := repo.UpdateUserSubscriptionStatusByStripeIDs(
		context.Background(),
		"cus_123",
		"sub_123",
		"past_due",
	)

	if !errors.Is(err, dbErr) {
		t.Fatalf("expected database error, got %v", err)
	}

	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatalf("unmet SQL expectations: %v", err)
	}
}

func TestSQLRepository_UpdateUserSubscriptionCancellationByStripeIDs(t *testing.T) {
	repo, mock := newBillingRepositoryTest(t)

	cancelAt := time.Date(
		2026, 11, 14, 16, 40, 36, 0, time.UTC,
	)

	mock.ExpectBegin()

	mock.ExpectQuery(
		`(?s)SELECT user_id.*FROM billing_customers`,
	).
		WithArgs("cus_123").
		WillReturnRows(
			sqlmock.NewRows([]string{"user_id"}).AddRow(19),
		)

	mock.ExpectQuery(
		`SELECT id FROM users WHERE id = \$1 FOR UPDATE`,
	).
		WithArgs(uint(19)).
		WillReturnRows(
			sqlmock.NewRows([]string{"id"}).AddRow(19),
		)

	mock.ExpectExec(
		`(?s)UPDATE user_subscriptions.*status = \$1.*cancel_at = \$2.*WHERE stripe_subscription_id = \$4`,
	).
		WithArgs(
			"active",
			cancelAt,
			sqlmock.AnyArg(),
			"sub_123",
			uint(19),
			"cus_123",
		).
		WillReturnResult(sqlmock.NewResult(0, 1))

	mock.ExpectCommit()

	err := repo.UpdateUserSubscriptionCancellationByStripeIDs(
		context.Background(),
		"cus_123",
		"sub_123",
		"active",
		&cancelAt,
	)

	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatalf("unmet SQL expectations: %v", err)
	}
}

func TestSQLRepository_UpdateUserSubscriptionCancellationByStripeIDs_NotFound(t *testing.T) {
	repo, mock := newBillingRepositoryTest(t)

	cancelAt := time.Date(
		2026, 11, 14, 16, 40, 36, 0, time.UTC,
	)

	mock.ExpectBegin()

	mock.ExpectQuery(
		`(?s)SELECT user_id.*FROM billing_customers`,
	).
		WithArgs("cus_123").
		WillReturnRows(
			sqlmock.NewRows([]string{"user_id"}).AddRow(19),
		)

	mock.ExpectQuery(
		`SELECT id FROM users WHERE id = \$1 FOR UPDATE`,
	).
		WithArgs(uint(19)).
		WillReturnRows(
			sqlmock.NewRows([]string{"id"}).AddRow(19),
		)

	mock.ExpectExec(
		`(?s)UPDATE user_subscriptions.*status = \$1.*cancel_at = \$2.*WHERE stripe_subscription_id = \$4`,
	).
		WithArgs(
			"active",
			cancelAt,
			sqlmock.AnyArg(),
			"sub_missing",
			uint(19),
			"cus_123",
		).
		WillReturnResult(sqlmock.NewResult(0, 0))

	mock.ExpectRollback()

	err := repo.UpdateUserSubscriptionCancellationByStripeIDs(
		context.Background(),
		"cus_123",
		"sub_missing",
		"active",
		&cancelAt,
	)

	if !errors.Is(err, ErrSubscriptionNotFound) {
		t.Fatalf("expected ErrSubscriptionNotFound, got %v", err)
	}

	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatalf("unmet SQL expectations: %v", err)
	}
}

func TestSQLRepository_UpdateUserSubscriptionCancellationByStripeIDs_Error(t *testing.T) {
	repo, mock := newBillingRepositoryTest(t)

	cancelAt := time.Date(
		2026, 11, 14, 16, 40, 36, 0, time.UTC,
	)

	dbErr := errors.New("database error")

	mock.ExpectBegin()

	mock.ExpectQuery(
		`(?s)SELECT user_id.*FROM billing_customers`,
	).
		WithArgs("cus_123").
		WillReturnRows(
			sqlmock.NewRows([]string{"user_id"}).AddRow(19),
		)

	mock.ExpectQuery(
		`SELECT id FROM users WHERE id = \$1 FOR UPDATE`,
	).
		WithArgs(uint(19)).
		WillReturnRows(
			sqlmock.NewRows([]string{"id"}).AddRow(19),
		)

	mock.ExpectExec(
		`(?s)UPDATE user_subscriptions.*status = \$1.*cancel_at = \$2.*WHERE stripe_subscription_id = \$4`,
	).
		WithArgs(
			"active",
			cancelAt,
			sqlmock.AnyArg(),
			"sub_123",
			uint(19),
			"cus_123",
		).
		WillReturnError(dbErr)

	mock.ExpectRollback()

	err := repo.UpdateUserSubscriptionCancellationByStripeIDs(
		context.Background(),
		"cus_123",
		"sub_123",
		"active",
		&cancelAt,
	)

	if !errors.Is(err, dbErr) {
		t.Fatalf("expected database error, got %v", err)
	}

	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatalf("unmet SQL expectations: %v", err)
	}
}

func TestSQLRepository_ReconcileUserSubscriptionByStripeIDs_Success(t *testing.T) {
	repo, mock := newBillingRepositoryTest(t)

	mock.ExpectBegin()

	// Resolve Stripe customer to Jobira user.
	mock.ExpectQuery(
		`(?s)SELECT user_id.*FROM billing_customers`,
	).
		WithArgs("cus_123").
		WillReturnRows(
			sqlmock.NewRows([]string{"user_id"}).AddRow(19),
		)

	// Lock the account owner.
	mock.ExpectQuery(
		`SELECT id FROM users WHERE id = \$1 FOR UPDATE`,
	).
		WithArgs(uint(19)).
		WillReturnRows(
			sqlmock.NewRows([]string{"id"}).AddRow(19),
		)

		// Reconcile subscription with Stripe identity validation.
	mock.ExpectQuery(familySecurityQuery).
		WithArgs(uint(19), "sub_123", uint(25)).
		WillReturnRows(
			familySecurityRows().AddRow(
				"cleaner",
				"solo",
				"cleaner",
				"solo",
			),
		)

	mock.ExpectExec(
		`(?s)UPDATE user_subscriptions.*status = \$1.*cancel_at = \$2.*plan_id = \$3.*WHERE stripe_subscription_id = \$5`,
	).
		WithArgs(
			"active",
			nil,
			uint(25),
			sqlmock.AnyArg(),
			"sub_123",
			uint(19),
			"cus_123",
		).
		WillReturnResult(sqlmock.NewResult(0, 1))

	mock.ExpectCommit()

	err := repo.ReconcileUserSubscriptionByStripeIDs(
		context.Background(),
		"cus_123",
		"sub_123",
		"active",
		nil,
		uint(25),
	)

	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatalf("unmet SQL expectations: %v", err)
	}
}

func TestSQLRepository_ReconcileUserSubscriptionByStripeIDs_NotFound(t *testing.T) {
	repo, mock := newBillingRepositoryTest(t)

	mock.ExpectBegin()

	mock.ExpectQuery(
		`(?s)SELECT user_id.*FROM billing_customers`,
	).
		WithArgs("cus_123").
		WillReturnRows(
			sqlmock.NewRows([]string{"user_id"}).AddRow(19),
		)

	mock.ExpectQuery(
		`SELECT id FROM users WHERE id = \$1 FOR UPDATE`,
	).
		WithArgs(uint(19)).
		WillReturnRows(
			sqlmock.NewRows([]string{"id"}).AddRow(19),
		)

	mock.ExpectQuery(familySecurityQuery).
		WithArgs(uint(19), "sub_missing", uint(25)).
		WillReturnRows(familySecurityRows())

	mock.ExpectQuery(
		`(?s)SELECT EXISTS.*FROM user_subscriptions`,
	).
		WithArgs(uint(19), "sub_missing").
		WillReturnRows(
			sqlmock.NewRows([]string{"exists"}).
				AddRow(false),
		)

	mock.ExpectRollback()

	err := repo.ReconcileUserSubscriptionByStripeIDs(
		context.Background(),
		"cus_123",
		"sub_missing",
		"active",
		nil,
		uint(25),
	)

	if !errors.Is(err, ErrSubscriptionNotFound) {
		t.Fatalf("expected ErrSubscriptionNotFound, got %v", err)
	}

	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatalf("unmet SQL expectations: %v", err)
	}
}

func TestSQLRepository_ReconcileUserSubscriptionByStripeIDs_Error(t *testing.T) {
	repo, mock := newBillingRepositoryTest(t)

	dbErr := errors.New("database error")

	mock.ExpectBegin()

	mock.ExpectQuery(
		`(?s)SELECT user_id.*FROM billing_customers`,
	).
		WithArgs("cus_123").
		WillReturnRows(
			sqlmock.NewRows([]string{"user_id"}).AddRow(19),
		)

	mock.ExpectQuery(
		`SELECT id FROM users WHERE id = \$1 FOR UPDATE`,
	).
		WithArgs(uint(19)).
		WillReturnRows(
			sqlmock.NewRows([]string{"id"}).AddRow(19),
		)

	mock.ExpectQuery(familySecurityQuery).
		WithArgs(uint(19), "sub_123", uint(25)).
		WillReturnRows(
			familySecurityRows().AddRow(
				"cleaner",
				"solo",
				"cleaner",
				"solo",
			),
		)

	mock.ExpectExec(
		`(?s)UPDATE user_subscriptions.*status = \$1.*cancel_at = \$2.*plan_id = \$3.*WHERE stripe_subscription_id = \$5`,
	).
		WithArgs(
			"active",
			nil,
			uint(25),
			sqlmock.AnyArg(),
			"sub_123",
			uint(19),
			"cus_123",
		).
		WillReturnError(dbErr)

	mock.ExpectRollback()

	err := repo.ReconcileUserSubscriptionByStripeIDs(
		context.Background(),
		"cus_123",
		"sub_123",
		"active",
		nil,
		uint(25),
	)

	if !errors.Is(err, dbErr) {
		t.Fatalf("expected database error, got %v", err)
	}

	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatalf("unmet SQL expectations: %v", err)
	}
}

var _ Repository = (*SQLRepository)(nil)



