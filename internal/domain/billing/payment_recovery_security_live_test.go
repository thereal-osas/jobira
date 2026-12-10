package billing

import (
	"context"
	"errors"
	"testing"
	"time"
)

func TestLivePaymentRecoveryRestoresSubscription(t *testing.T) {
	repo, _, end := newLivePricedRenewalFixture(t)
	ctx := context.Background()

	err := repo.UpdateUserSubscriptionStatusByStripeIDs(
		ctx,
		"cus_renewal",
		"sub_renewal",
		"past_due",
	)

	if err != nil {
		t.Fatal(err)
	}

	assertRecoverySecurityState(
		t, repo, "past_due", nil,
	)

	nextStart := end
	nextEnd := end.AddDate(0, 1, 0)

	err = repo.RenewUserSubscriptionWithPlan(
		ctx,
		"cus_renewal",
		"sub_renewal",
		nextStart,
		nextEnd,
		2,
		"price_monthly",
	)

	if err != nil {
		t.Fatal(err)
	}

	assertRecoverySecurityState(
		t, repo, "active", nil,
	)

	assertLiveRenewalPeriod(
		t, repo, nextStart, nextEnd,
	)

	t.Log("Successful payment restored active subscription")
}

func TestLivePaymentRecoveryPreservesCancellation(t *testing.T) {
	repo, _, end := newLivePricedRenewalFixture(t)
	ctx := context.Background()

	deadline := end.Add(-24 * time.Hour)

	setRecoverySecurityDeadline(t, repo, deadline)

	err := repo.UpdateUserSubscriptionStatusByStripeIDs(
		ctx,
		"cus_renewal",
		"sub_renewal",
		"past_due",
	)

	if err != nil {
		t.Fatal(err)
	}

	assertRecoverySecurityState(
		t, repo, "past_due", &deadline,
	)

	nextStart := end
	nextEnd := end.AddDate(0, 1, 0)

	err = repo.RenewUserSubscriptionWithPlan(
		ctx,
		"cus_renewal",
		"sub_renewal",
		nextStart,
		nextEnd,
		2,
		"price_monthly",
	)

	if err != nil {
		t.Fatal(err)
	}

	assertRecoverySecurityState(
		t, repo, "active", &deadline,
	)

	assertLiveRenewalPeriod(
		t, repo, nextStart, nextEnd,
	)

	t.Log("Payment recovery preserved cancellation deadline")
}

func TestLivePaymentRecoveryRejectsTerminalSubscription(t *testing.T) {
	for _, status := range []string{
		"cancelled",
		"canceled",
		"expired",
	} {
		t.Run(status, func(t *testing.T) {
			repo, start, end :=
				newLivePricedRenewalFixture(t)

			ctx := context.Background()

			_, err := repo.db.ExecContext(
				ctx,
				`UPDATE user_subscriptions
                 SET status = $1
                 WHERE user_id = 900001`,
				status,
			)

			if err != nil {
				t.Fatal(err)
			}

			err = repo.RenewUserSubscriptionWithPlan(
				ctx,
				"cus_renewal",
				"sub_renewal",
				end,
				end.AddDate(0, 1, 0),
				2,
				"price_monthly",
			)

			if !errors.Is(err, ErrSubscriptionNotFound) {
				t.Fatalf(
					"expected terminal subscription rejection, got %v",
					err,
				)
			}

			assertRecoverySecurityState(
				t, repo, status, nil,
			)

			assertLiveRenewalPeriod(
				t, repo, start, end,
			)
		})
	}
}

func TestLivePaymentRecoveryRejectsUnsafeRenewals(t *testing.T) {
	tests := []struct {
		name           string
		customerID     string
		subscriptionID string
		priceID        string
		stale          bool
		expected       error
	}{
		{
			name:           "incorrect customer",
			customerID:     "cus_other",
			subscriptionID: "sub_renewal",
			priceID:        "price_monthly",
			expected:       ErrSubscriptionNotFound,
		},
		{
			name:           "incorrect subscription",
			customerID:     "cus_renewal",
			subscriptionID: "sub_other",
			priceID:        "price_monthly",
			expected:       ErrSubscriptionNotFound,
		},
		{
			name:           "incorrect Stripe price",
			customerID:     "cus_renewal",
			subscriptionID: "sub_renewal",
			priceID:        "price_annual",
			expected:       ErrSubscriptionPriceMismatch,
		},
		{
			name:           "outdated billing period",
			customerID:     "cus_renewal",
			subscriptionID: "sub_renewal",
			priceID:        "price_monthly",
			stale:          true,
			expected:       ErrStaleSubscriptionPeriod,
		},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			repo, start, end :=
				newLivePricedRenewalFixture(t)

			ctx := context.Background()
			deadline := end.Add(-24 * time.Hour)

			setRecoverySecurityDeadline(
				t, repo, deadline,
			)

			err := repo.UpdateUserSubscriptionStatusByStripeIDs(
				ctx,
				"cus_renewal",
				"sub_renewal",
				"past_due",
			)

			if err != nil {
				t.Fatal(err)
			}

			nextStart := end
			nextEnd := end.AddDate(0, 1, 0)

			if test.stale {
				nextStart = start.Add(-time.Hour)
				nextEnd = end.Add(-time.Hour)
			}

			err = repo.RenewUserSubscriptionWithPlan(
				ctx,
				test.customerID,
				test.subscriptionID,
				nextStart,
				nextEnd,
				2,
				test.priceID,
			)

			if !errors.Is(err, test.expected) {
				t.Fatalf(
					"expected %v, got %v",
					test.expected,
					err,
				)
			}

			assertRecoverySecurityState(
				t, repo, "past_due", &deadline,
			)

			assertLiveRenewalPeriod(
				t, repo, start, end,
			)
		})
	}
}
