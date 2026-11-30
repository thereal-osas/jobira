package billing

import (
	"context"
	"errors"
	"testing"
	"time"
)

func newLiveRenewalFixture(t *testing.T) (
	*SQLRepository,
	time.Time,
	time.Time,
) {
	t.Helper()

	repo := newLiveWebhookRepository(t)

	start := time.Date(
		2026, time.November, 25,
		12, 0, 0, 0, time.UTC,
	)

	end := start.AddDate(0, 1, 0)

	_, err := repo.db.Exec(`
        CREATE TABLE users (
            id BIGINT PRIMARY KEY
        );

        CREATE TABLE billing_customers (
            user_id BIGINT PRIMARY KEY,
            stripe_customer_id TEXT NOT NULL UNIQUE
        );

        CREATE TABLE user_subscriptions (
            LIKE public.user_subscriptions INCLUDING ALL
        );

        INSERT INTO users(id)
        VALUES (900001), (900002);

        INSERT INTO billing_customers(
            user_id, stripe_customer_id
        )
        VALUES
            (900001, 'cus_renewal'),
            (900002, 'cus_other');
    `)

	if err != nil {
		t.Fatal(err)
	}

	_, err = repo.db.Exec(`
        INSERT INTO user_subscriptions(
            id,
            user_id,
            plan_id,
            status,
            stripe_subscription_id,
            current_period_start,
            current_period_end
        )
        VALUES(
            900001,
            900001,
            2,
            'active',
            'sub_renewal',
            $1,
            $2
        )
    `, start, end)

	if err != nil {
		t.Fatal(err)
	}

	return repo, start, end
}

func assertLiveRenewalPeriod(
	t *testing.T,
	repo *SQLRepository,
	expectedStart time.Time,
	expectedEnd time.Time,
) {
	t.Helper()

	var actualStart time.Time
	var actualEnd time.Time

	err := repo.db.QueryRow(`
        SELECT
            current_period_start,
            current_period_end
        FROM user_subscriptions
        WHERE user_id = 900001
    `).Scan(&actualStart, &actualEnd)

	if err != nil {
		t.Fatal(err)
	}

	if !actualStart.Equal(expectedStart) ||
		!actualEnd.Equal(expectedEnd) {
		t.Fatalf(
			"unexpected period: %v to %v; expected %v to %v",
			actualStart,
			actualEnd,
			expectedStart,
			expectedEnd,
		)
	}
}

func TestLiveRenewalRejectsOlderPeriodStart(t *testing.T) {
	repo, start, end := newLiveRenewalFixture(t)

	err := repo.UpdateUserSubscriptionRenewalByStripeIDs(
		context.Background(),
		"cus_renewal",
		"sub_renewal",
		start.Add(-24*time.Hour),
		end,
	)

	if !errors.Is(err, ErrStaleSubscriptionPeriod) {
		t.Fatalf("expected stale period error, got %v", err)
	}

	assertLiveRenewalPeriod(t, repo, start, end)

	t.Log("Older period start rejected")
	t.Log("Existing subscription period preserved")
}

func TestLiveRenewalRejectsOlderPeriodEnd(t *testing.T) {
	repo, start, end := newLiveRenewalFixture(t)

	err := repo.UpdateUserSubscriptionRenewalByStripeIDs(
		context.Background(),
		"cus_renewal",
		"sub_renewal",
		start,
		end.Add(-24*time.Hour),
	)

	if !errors.Is(err, ErrStaleSubscriptionPeriod) {
		t.Fatalf("expected stale period error, got %v", err)
	}

	assertLiveRenewalPeriod(t, repo, start, end)

	t.Log("Older expiry rejected")
	t.Log("Existing subscription period preserved")
}

func TestLiveRenewalValidPeriodAndIdentity(t *testing.T) {
	repo, start, end := newLiveRenewalFixture(t)

	nextStart := end
	nextEnd := end.AddDate(0, 1, 0)

	err := repo.UpdateUserSubscriptionRenewalByStripeIDs(
		context.Background(),
		"cus_other",
		"sub_renewal",
		nextStart,
		nextEnd,
	)

	if !errors.Is(err, ErrSubscriptionNotFound) {
		t.Fatalf("expected customer mismatch rejection, got %v", err)
	}

	assertLiveRenewalPeriod(t, repo, start, end)

	err = repo.UpdateUserSubscriptionRenewalByStripeIDs(
		context.Background(),
		"cus_renewal",
		"sub_other",
		nextStart,
		nextEnd,
	)

	if !errors.Is(err, ErrSubscriptionNotFound) {
		t.Fatalf("expected subscription mismatch rejection, got %v", err)
	}

	assertLiveRenewalPeriod(t, repo, start, end)

	err = repo.UpdateUserSubscriptionRenewalByStripeIDs(
		context.Background(),
		"cus_renewal",
		"sub_renewal",
		nextStart,
		nextEnd,
	)

	if err != nil {
		t.Fatalf("valid renewal rejected: %v", err)
	}

	assertLiveRenewalPeriod(t, repo, nextStart, nextEnd)

	t.Log("Incorrect customer rejected")
	t.Log("Incorrect subscription rejected")
	t.Log("Valid renewal successfully applied")
}
