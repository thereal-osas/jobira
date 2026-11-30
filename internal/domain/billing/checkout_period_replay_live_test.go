package billing

import (
	"context"
	"testing"
	"time"
)

func TestLiveCheckoutPeriodReplayPreservesPeriods(t *testing.T) {
	repo, start, end := newLiveCheckoutReplayFixture(t)

	err := repo.ReplaceUserSubscriptionFromCheckout(
		context.Background(),
		900001,
		2,
		"sub_renewal",
		end,
		end.AddDate(0, 1, 0),
	)

	if err != nil {
		t.Fatal(err)
	}

	assertLiveRenewalPeriod(t, repo, start, end)
	assertCheckoutReplayPlan(t, repo, 2)
	assertRecoverySecurityState(t, repo, "active", nil)
}

func TestLiveActivationPeriodReplayPreservesPeriods(t *testing.T) {
	repo, start, end := newLiveCheckoutReplayFixture(t)

	err := repo.ActivateUserSubscription(
		context.Background(),
		900001,
		2,
		"sub_renewal",
		end,
		end.AddDate(0, 1, 0),
	)

	if err != nil {
		t.Fatal(err)
	}

	assertLiveRenewalPeriod(t, repo, start, end)
	assertCheckoutReplayPlan(t, repo, 2)
	assertRecoverySecurityState(t, repo, "active", nil)
}

func TestLiveCheckoutPeriodReplayPreservesFullState(t *testing.T) {
	for _, status := range []string{
		"active",
		"past_due",
		"cancelled",
		"canceled",
		"incomplete_expired",
	} {
		t.Run(status, func(t *testing.T) {
			repo, start, end := newLiveCheckoutReplayFixture(t)

			deadline := end.Add(-24 * time.Hour)

			_, err := repo.db.Exec(`
                UPDATE user_subscriptions
                SET status = $1,
                    plan_id = 3,
                    cancel_at = $2
                WHERE user_id = 900001
            `, status, deadline)

			if err != nil {
				t.Fatal(err)
			}

			err = repo.ReplaceUserSubscriptionFromCheckout(
				context.Background(),
				900001,
				2,
				"sub_renewal",
				end,
				end.AddDate(1, 0, 0),
			)

			if err != nil {
				t.Fatal(err)
			}

			assertLiveRenewalPeriod(
				t, repo, start, end,
			)

			assertCheckoutReplayPlan(t, repo, 3)

			assertRecoverySecurityState(
				t, repo, status, &deadline,
			)
		})
	}
}

func TestLiveCheckoutPeriodReplayAllowsVerifiedRenewal(t *testing.T) {
	repo, _, end := newLiveCheckoutReplayFixture(t)

	nextStart := end
	nextEnd := end.AddDate(1, 0, 0)

	err := repo.RenewUserSubscriptionWithPlan(
		context.Background(),
		"cus_renewal",
		"sub_renewal",
		nextStart,
		nextEnd,
		3,
		"price_annual",
	)

	if err != nil {
		t.Fatal(err)
	}

	assertLiveRenewalPeriod(
		t, repo, nextStart, nextEnd,
	)

	assertCheckoutReplayPlan(t, repo, 3)

	err = repo.ReplaceUserSubscriptionFromCheckout(
		context.Background(),
		900001,
		2,
		"sub_renewal",
		nextEnd,
		nextEnd.AddDate(1, 0, 0),
	)

	if err != nil {
		t.Fatal(err)
	}

	assertLiveRenewalPeriod(
		t, repo, nextStart, nextEnd,
	)

	assertCheckoutReplayPlan(t, repo, 3)
	assertRecoverySecurityState(t, repo, "active", nil)
}
