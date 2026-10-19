package billing

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"os"
	"testing"
	"time"

	"github.com/lib/pq"
)

func TestIntegration_SubscriptionResubscription(t *testing.T) {
	dsn := os.Getenv("JOBIRA_TEST_DATABASE_URL")
	if dsn == "" {
		t.Skip("JOBIRA_TEST_DATABASE_URL not configured")
	}

	ctx := context.Background()

	adminDB, err := sql.Open("postgres", dsn)
	if err != nil {
		t.Fatal(err)
	}
	defer adminDB.Close()

	if err := adminDB.PingContext(ctx); err != nil {
		t.Fatal(err)
	}

	schema := fmt.Sprintf("billing_test_%d", time.Now().UnixNano())

	_, err = adminDB.ExecContext(
		ctx,
		"CREATE SCHEMA "+pq.QuoteIdentifier(schema),
	)
	if err != nil {
		t.Fatal(err)
	}

	defer func() {
		_, dropErr := adminDB.ExecContext(
			context.Background(),
			"DROP SCHEMA IF EXISTS "+
				pq.QuoteIdentifier(schema)+" CASCADE",
		)
		if dropErr != nil {
			t.Errorf("failed to remove test schema: %v", dropErr)
		}
	}()

	testDSN, err := pq.ParseURL(dsn)
	if err != nil {
		// Support PostgreSQL keyword-style connection strings.
		testDSN = dsn
	}

	testDSN += " search_path=" + schema

	db, err := sql.Open("postgres", testDSN)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()

	_, err = db.ExecContext(ctx, `
		CREATE TABLE user_subscriptions (
			id BIGSERIAL PRIMARY KEY,
			user_id BIGINT NOT NULL UNIQUE,
			plan_id BIGINT,
			status TEXT NOT NULL DEFAULT 'trial',
			stripe_subscription_id TEXT,
			current_period_start TIMESTAMP,
			current_period_end TIMESTAMP,
			created_at TIMESTAMP NOT NULL DEFAULT NOW(),
			updated_at TIMESTAMP NOT NULL DEFAULT NOW()
		)
	`)
	if err != nil {
		t.Fatal(err)
	}

	repo := NewSQLRepository(db)

	userID := uint(999001)
	planID := uint(13)

	startA := time.Date(2026, 10, 1, 12, 0, 0, 0, time.UTC)
	endA := startA.AddDate(0, 1, 0)

	startB := time.Date(2026, 11, 15, 12, 0, 0, 0, time.UTC)
	endB := startB.AddDate(0, 1, 0)

	// 1. Activate subscription A.
	err = repo.ActivateUserSubscription(
		ctx, userID, planID, "sub_test_A", startA, endA,
	)
	if err != nil {
		t.Fatalf("activate A: %v", err)
	}

	// 2. Cancel subscription A.
	_, err = db.ExecContext(ctx, `
		UPDATE user_subscriptions
		SET status = 'cancelled'
		WHERE user_id = $1
	`, userID)
	if err != nil {
		t.Fatal(err)
	}

	// 3. Old checkout must not reactivate cancelled A.
	err = repo.ActivateUserSubscription(
		ctx, userID, planID, "sub_test_A", startA, endA,
	)
	if !errors.Is(err, ErrSubscriptionNotFound) {
		t.Fatalf("expected cancelled replay rejection, got %v", err)
	}

	// 4. New subscription B must activate.
	err = repo.ActivateUserSubscription(
		ctx, userID, planID, "sub_test_B", startB, endB,
	)
	if err != nil {
		t.Fatalf("activate B: %v", err)
	}

	// 5. Old subscription A must not replace B.
	err = repo.ActivateUserSubscription(
		ctx, userID, planID, "sub_test_A", startA, endA,
	)
	if !errors.Is(err, ErrSubscriptionNotFound) {
		t.Fatalf("expected stale A rejection, got %v", err)
	}

	var subscriptionID, status string

	err = db.QueryRowContext(ctx, `
		SELECT stripe_subscription_id, status
		FROM user_subscriptions
		WHERE user_id = $1
	`, userID).Scan(&subscriptionID, &status)
	if err != nil {
		t.Fatal(err)
	}

	if subscriptionID != "sub_test_B" || status != "active" {
		t.Fatalf(
			"unexpected final subscription: %s (%s)",
			subscriptionID, status,
		)
	}

	t.Log("PASS: A activated, cancelled, replay rejected, B activated, old A rejected")
}

func TestIntegration_SubscriptionPaymentRecovery(t *testing.T) {
	dsn := os.Getenv("JOBIRA_TEST_DATABASE_URL")
	if dsn == "" {
		t.Skip("JOBIRA_TEST_DATABASE_URL not configured")
	}

	ctx := context.Background()

	adminDB, err := sql.Open("postgres", dsn)
	if err != nil {
		t.Fatal(err)
	}
	defer adminDB.Close()

	if err := adminDB.PingContext(ctx); err != nil {
		t.Fatal(err)
	}

	schema := fmt.Sprintf(
		"billing_recovery_test_%d",
		time.Now().UnixNano(),
	)

	_, err = adminDB.ExecContext(
		ctx,
		"CREATE SCHEMA "+pq.QuoteIdentifier(schema),
	)
	if err != nil {
		t.Fatal(err)
	}

	defer func() {
		_, dropErr := adminDB.ExecContext(
			context.Background(),
			"DROP SCHEMA IF EXISTS "+
				pq.QuoteIdentifier(schema)+" CASCADE",
		)
		if dropErr != nil {
			t.Errorf("failed to remove test schema: %v", dropErr)
		}
	}()

	testDSN, err := pq.ParseURL(dsn)
	if err != nil {
		testDSN = dsn
	}
	testDSN += " search_path=" + schema

	db, err := sql.Open("postgres", testDSN)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()

	_, err = db.ExecContext(ctx, `
		CREATE TABLE billing_customers (
			id BIGSERIAL PRIMARY KEY,
			user_id BIGINT NOT NULL UNIQUE,
			stripe_customer_id TEXT NOT NULL UNIQUE
		);

		CREATE TABLE user_subscriptions (
			id BIGSERIAL PRIMARY KEY,
			user_id BIGINT NOT NULL UNIQUE,
			plan_id BIGINT,
			status TEXT NOT NULL DEFAULT 'trial',
			stripe_subscription_id TEXT,
			current_period_start TIMESTAMP,
			current_period_end TIMESTAMP,
			cancel_at TIMESTAMP,
			created_at TIMESTAMP NOT NULL DEFAULT NOW(),
			updated_at TIMESTAMP NOT NULL DEFAULT NOW()
		);
	`)
	if err != nil {
		t.Fatal(err)
	}

	const (
		userID     = uint(999002)
		planID     = uint(13)
		customerID = "cus_recovery_test"
		subA       = "sub_recovery_A"
		subB       = "sub_recovery_B"
	)

	_, err = db.ExecContext(ctx, `
		INSERT INTO billing_customers (
			user_id,
			stripe_customer_id
		)
		VALUES ($1, $2)
	`, userID, customerID)
	if err != nil {
		t.Fatal(err)
	}

	repo := NewSQLRepository(db)

	startA := time.Date(2026, 10, 1, 12, 0, 0, 0, time.UTC)
	endA := startA.AddDate(0, 1, 0)

	startRenewed := endA
	endRenewed := startRenewed.AddDate(0, 1, 0)

	startB := endRenewed.AddDate(0, 0, 1)
	endB := startB.AddDate(0, 1, 0)

	assertSubscription := func(
		wantID string,
		wantStatus string,
		wantEnd time.Time,
	) {
		t.Helper()

		var gotID, gotStatus string
		var gotEnd time.Time

		err := db.QueryRowContext(ctx, `
			SELECT
				stripe_subscription_id,
				status,
				current_period_end
			FROM user_subscriptions
			WHERE user_id = $1
		`, userID).Scan(&gotID, &gotStatus, &gotEnd)
		if err != nil {
			t.Fatal(err)
		}

		if gotID != wantID {
			t.Fatalf(
				"subscription ID: expected %q, got %q",
				wantID, gotID,
			)
		}

		if gotStatus != wantStatus {
			t.Fatalf(
				"status: expected %q, got %q",
				wantStatus, gotStatus,
			)
		}

		if !gotEnd.Equal(wantEnd) {
			t.Fatalf(
				"period end: expected %v, got %v",
				wantEnd, gotEnd,
			)
		}
	}

	// 1. Create an active subscription.
	err = repo.ActivateUserSubscription(
		ctx, userID, planID, subA, startA, endA,
	)
	if err != nil {
		t.Fatalf("activate subscription A: %v", err)
	}

	assertSubscription(subA, "active", endA)

	// 2. Simulate a failed payment.
	err = repo.UpdateUserSubscriptionStatusByStripeIDs(
		ctx,
		customerID,
		subA,
		"past_due",
	)
	if err != nil {
		t.Fatalf("mark subscription past_due: %v", err)
	}

	assertSubscription(subA, "past_due", endA)

	// 3. Successful payment restores active status.
	err = repo.UpdateUserSubscriptionRenewalByStripeIDs(
		ctx,
		customerID,
		subA,
		startRenewed,
		endRenewed,
	)
	if err != nil {
		t.Fatalf("recover payment: %v", err)
	}

	assertSubscription(subA, "active", endRenewed)
	t.Log("PASS: past_due -> active payment recovery")

	// 4. An older invoice cannot shorten the billing period.
	err = repo.UpdateUserSubscriptionRenewalByStripeIDs(
		ctx,
		customerID,
		subA,
		startA,
		endA,
	)
	if !errors.Is(err, ErrStaleSubscriptionPeriod) {
		t.Fatalf(
			"expected stale period rejection, got %v",
			err,
		)
	}

	assertSubscription(subA, "active", endRenewed)
	t.Log("PASS: stale invoice rejected")

	// 5. Cancel subscription A.
	err = repo.UpdateUserSubscriptionStatusByStripeIDs(
		ctx,
		customerID,
		subA,
		"cancelled",
	)
	if err != nil {
		t.Fatalf("cancel subscription A: %v", err)
	}

	assertSubscription(subA, "cancelled", endRenewed)

	// 6. A cancelled subscription cannot renew.
	err = repo.UpdateUserSubscriptionRenewalByStripeIDs(
		ctx,
		customerID,
		subA,
		startRenewed,
		endRenewed,
	)
	if !errors.Is(err, ErrSubscriptionNotFound) {
		t.Fatalf(
			"expected cancelled renewal rejection, got %v",
			err,
		)
	}

	assertSubscription(subA, "cancelled", endRenewed)
	t.Log("PASS: cancelled subscription renewal rejected")

	// 7. A replacement subscription may activate.
	err = repo.ActivateUserSubscription(
		ctx, userID, planID, subB, startB, endB,
	)
	if err != nil {
		t.Fatalf("activate replacement subscription: %v", err)
	}

	assertSubscription(subB, "active", endB)

	// 8. An invoice for the old subscription cannot affect B.
	err = repo.UpdateUserSubscriptionRenewalByStripeIDs(
		ctx,
		customerID,
		subA,
		startRenewed,
		endRenewed,
	)
	if !errors.Is(err, ErrSubscriptionNotFound) {
		t.Fatalf(
			"expected old subscription rejection, got %v",
			err,
		)
	}

	assertSubscription(subB, "active", endB)
	t.Log("PASS: old subscription invoice cannot modify replacement")
}
