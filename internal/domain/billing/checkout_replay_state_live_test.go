package billing

import (
	"context"
	"testing"
	"time"
)

func assertCheckoutReplayPlan(
	t *testing.T,
	repo *SQLRepository,
	expected uint,
) {
	t.Helper()

	var actual uint

	err := repo.db.QueryRow(`
        SELECT plan_id
        FROM user_subscriptions
        WHERE user_id = 900001
    `).Scan(&actual)

	if err != nil {
		t.Fatal(err)
	}

	if actual != expected {
		t.Fatalf(
			"expected plan %d, got %d",
			expected,
			actual,
		)
	}
}

func TestLiveCheckoutReplayPreservesNewerPlan(t *testing.T) {
	repo, start, end := newLiveCheckoutReplayFixture(t)

	_, err := repo.db.Exec(`
        UPDATE user_subscriptions
        SET plan_id = 3
        WHERE user_id = 900001
    `)
	if err != nil {
		t.Fatal(err)
	}

	err = repo.ReplaceUserSubscriptionFromCheckout(
		context.Background(),
		900001,
		2,
		"sub_renewal",
		start,
		end,
	)

	if err != nil {
		t.Fatal(err)
	}

	assertCheckoutReplayPlan(t, repo, 3)
	assertRecoverySecurityState(t, repo, "active", nil)
}

func TestLiveCheckoutReplayPreservesTerminalStatus(t *testing.T) {
	for _, status := range []string{
		"cancelled",
		"canceled",
		"incomplete_expired",
	} {
		t.Run(status, func(t *testing.T) {
			repo, start, end := newLiveCheckoutReplayFixture(t)

			_, err := repo.db.Exec(`
                UPDATE user_subscriptions
                SET status = $1
                WHERE user_id = 900001
            `, status)
			if err != nil {
				t.Fatal(err)
			}

			err = repo.ReplaceUserSubscriptionFromCheckout(
				context.Background(),
				900001,
				2,
				"sub_renewal",
				start,
				end,
			)

			if err != nil {
				t.Fatal(err)
			}

			assertRecoverySecurityState(
				t, repo, status, nil,
			)

			assertCheckoutReplayPlan(t, repo, 2)
		})
	}
}

func TestLiveCheckoutReplayPreservesPaymentFailure(t *testing.T) {
	repo, start, end := newLiveCheckoutReplayFixture(t)

	deadline := end.Add(-24 * time.Hour)

	_, err := repo.db.Exec(`
        UPDATE user_subscriptions
        SET status = 'past_due',
            cancel_at = $1
        WHERE user_id = 900001
    `, deadline)

	if err != nil {
		t.Fatal(err)
	}

	err = repo.ReplaceUserSubscriptionFromCheckout(
		context.Background(),
		900001,
		2,
		"sub_renewal",
		start,
		end,
	)

	if err != nil {
		t.Fatal(err)
	}

	assertRecoverySecurityState(
		t, repo, "past_due", &deadline,
	)
}

func TestLiveActivationReplayPreservesNewerPlan(t *testing.T) {
	repo, start, end := newLiveCheckoutReplayFixture(t)

	_, err := repo.db.Exec(`
        UPDATE user_subscriptions
        SET plan_id = 3
        WHERE user_id = 900001
    `)
	if err != nil {
		t.Fatal(err)
	}

	err = repo.ActivateUserSubscription(
		context.Background(),
		900001,
		2,
		"sub_renewal",
		start,
		end,
	)

	if err != nil {
		t.Fatal(err)
	}

	assertCheckoutReplayPlan(t, repo, 3)
	assertRecoverySecurityState(t, repo, "active", nil)
}

func newLiveCheckoutReplayFixture(
	t *testing.T,
) (*SQLRepository, time.Time, time.Time) {
	t.Helper()

	repo, start, end := newLivePricedRenewalFixture(t)

	_, err := repo.db.Exec(`
        CREATE TABLE billing_checkout_sessions (
            LIKE public.billing_checkout_sessions INCLUDING ALL
        )
    `)

	if err != nil {
		t.Fatalf("create isolated checkout fixture: %v", err)
	}

	return repo, start, end
}
