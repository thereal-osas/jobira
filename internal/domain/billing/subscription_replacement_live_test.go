package billing

import (
	"context"
	"database/sql"
	"errors"
	"testing"
	"time"
)

func TestLiveSubscriptionReplacementSecurity(t *testing.T) {
	repo := newLiveWebhookRepository(t)

	ctx, cancel := context.WithTimeout(
		context.Background(),
		30*time.Second,
	)
	defer cancel()

	statements := []string{
		`
        CREATE TABLE users (
            id BIGINT PRIMARY KEY
        )
        `,
		`
        CREATE TABLE billing_checkout_sessions (
            LIKE public.billing_checkout_sessions
            INCLUDING ALL
        )
        `,
		`
        CREATE TABLE user_subscriptions (
            LIKE public.user_subscriptions
            INCLUDING ALL
        )
        `,
		`
        INSERT INTO users (id)
        VALUES (900001)
        `,
		`
        INSERT INTO billing_checkout_sessions (
            id,
            user_id,
            plan_id,
            stripe_session_id,
            stripe_customer_id,
            stripe_subscription_id,
            status
        )
        VALUES
            (
                900001, 900001, 2,
                'cs_old', 'cus_test',
                'sub_old', 'completed'
            ),
            (
                900002, 900001, 3,
                'cs_new', 'cus_test',
                'sub_new', 'completed'
            )
        `,
	}

	for _, statement := range statements {
		if _, err := repo.db.ExecContext(
			ctx,
			statement,
		); err != nil {
			t.Fatal(err)
		}
	}

	start := time.Date(
		2026, 11, 1, 0, 0, 0, 0, time.UTC,
	)

	end := start.AddDate(0, 1, 0)

	replace := func(
		planID uint,
		subscriptionID string,
		periodStart time.Time,
		periodEnd time.Time,
	) error {
		return repo.ReplaceUserSubscriptionFromCheckout(
			ctx,
			900001,
			planID,
			subscriptionID,
			periodStart,
			periodEnd,
		)
	}

	if err := replace(
		2, "sub_old", start, end,
	); err != nil {
		t.Fatalf("initial activation failed: %v", err)
	}

	cancellation := end.AddDate(0, 0, -1)

	_, err := repo.db.ExecContext(
		ctx,
		`
        UPDATE user_subscriptions
        SET cancel_at = $1
        WHERE user_id = 900001
        `,
		cancellation,
	)

	if err != nil {
		t.Fatal(err)
	}

	if err := replace(
		2, "sub_old", start, end,
	); err != nil {
		t.Fatalf("same subscription replay failed: %v", err)
	}

	var cancelAt sql.NullTime

	err = repo.db.QueryRowContext(
		ctx,
		`
        SELECT cancel_at
        FROM user_subscriptions
        WHERE user_id = 900001
        `,
	).Scan(&cancelAt)

	if err != nil {
		t.Fatal(err)
	}

	if !cancelAt.Valid || !cancelAt.Time.Equal(cancellation) {
		t.Fatal("same subscription lost cancellation date")
	}

	t.Log("TEST 1 PASSED: Cancellation date preserved")

	if err := replace(
		3, "sub_new", start, end,
	); err != nil {
		t.Fatalf("new subscription replacement failed: %v", err)
	}

	err = replace(
		2,
		"sub_old",
		start.AddDate(0, 1, 0),
		end.AddDate(0, 1, 0),
	)

	if !errors.Is(err, ErrStaleSubscriptionPeriod) {
		t.Fatalf("older checkout was not rejected: %v", err)
	}

	t.Log("TEST 2 PASSED: Older checkout rejected")

	err = replace(
		3,
		"sub_new",
		start.AddDate(0, -1, 0),
		end.AddDate(0, -1, 0),
	)

	if !errors.Is(err, ErrStaleSubscriptionPeriod) {
		t.Fatalf("backwards billing period accepted: %v", err)
	}

	var subscriptionID string
	var planID uint
	var periodEnd time.Time

	err = repo.db.QueryRowContext(
		ctx,
		`
        SELECT
            stripe_subscription_id,
            plan_id,
            current_period_end,
            cancel_at
        FROM user_subscriptions
        WHERE user_id = 900001
        `,
	).Scan(
		&subscriptionID,
		&planID,
		&periodEnd,
		&cancelAt,
	)

	if err != nil {
		t.Fatal(err)
	}

	if subscriptionID != "sub_new" || planID != 3 {
		t.Fatal("new subscription was overwritten")
	}

	if !periodEnd.Equal(end) {
		t.Fatal("billing period changed unexpectedly")
	}

	if cancelAt.Valid {
		t.Fatal("obsolete cancellation date was retained")
	}

	t.Log("TEST 3 PASSED: Subscription and period protected")
	t.Log("Obsolete cancellation date cleared")
}
