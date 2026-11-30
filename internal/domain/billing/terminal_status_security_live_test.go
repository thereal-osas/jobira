package billing

import (
	"context"
	"errors"
	"testing"
	"time"
)

func TestLiveTerminalSecurityRejectsStatusReactivation(t *testing.T) {
	for _, terminal := range []string{
		"cancelled", "canceled", "incomplete_expired",
	} {
		for _, incoming := range []string{
			"active", "past_due", "trialing", "unpaid",
		} {
			t.Run(terminal+"_to_"+incoming, func(t *testing.T) {
				repo, start, end := newLivePricedRenewalFixture(t)

				_, err := repo.db.Exec(`
                    UPDATE user_subscriptions
                    SET status = $1
                    WHERE user_id = 900001
                `, terminal)
				if err != nil {
					t.Fatal(err)
				}

				err = repo.UpdateUserSubscriptionStatusByStripeIDs(
					context.Background(),
					"cus_renewal",
					"sub_renewal",
					incoming,
				)

				if !errors.Is(err, ErrSubscriptionNotFound) {
					t.Fatalf("expected rejected transition, got %v", err)
				}

				assertRecoverySecurityState(
					t, repo, terminal, nil,
				)

				assertLiveRenewalPeriod(
					t, repo, start, end,
				)
			})
		}
	}
}

func TestLiveTerminalSecurityRejectsCancellationReactivation(t *testing.T) {
	for _, terminal := range []string{
		"cancelled", "canceled", "incomplete_expired",
	} {
		t.Run(terminal, func(t *testing.T) {
			repo, _, end := newLivePricedRenewalFixture(t)

			_, err := repo.db.Exec(`
                UPDATE user_subscriptions
                SET status = $1
                WHERE user_id = 900001
            `, terminal)
			if err != nil {
				t.Fatal(err)
			}

			deadline := end.Add(-24 * time.Hour)

			err = repo.UpdateUserSubscriptionCancellationByStripeIDs(
				context.Background(),
				"cus_renewal",
				"sub_renewal",
				"active",
				&deadline,
			)

			if !errors.Is(err, ErrSubscriptionNotFound) {
				t.Fatalf("expected rejected transition, got %v", err)
			}

			assertRecoverySecurityState(
				t, repo, terminal, nil,
			)
		})
	}
}

func TestLiveTerminalSecurityRejectsReconciliationReactivation(t *testing.T) {
	for _, terminal := range []string{
		"cancelled", "canceled", "incomplete_expired",
	} {
		t.Run(terminal, func(t *testing.T) {
			repo, start, end := newLivePricedRenewalFixture(t)

			_, err := repo.db.Exec(`
                UPDATE user_subscriptions
                SET status = $1
                WHERE user_id = 900001
            `, terminal)
			if err != nil {
				t.Fatal(err)
			}

			err = repo.ReconcileUserSubscriptionByStripeIDs(
				context.Background(),
				"cus_renewal",
				"sub_renewal",
				"active",
				nil,
				3,
			)

			if !errors.Is(err, ErrSubscriptionNotFound) {
				t.Fatalf("expected rejected transition, got %v", err)
			}

			var planID uint

			err = repo.db.QueryRow(`
                SELECT plan_id
                FROM user_subscriptions
                WHERE user_id = 900001
            `).Scan(&planID)

			if err != nil {
				t.Fatal(err)
			}

			if planID != 2 {
				t.Fatalf("terminal subscription plan changed: %d", planID)
			}

			assertRecoverySecurityState(
				t, repo, terminal, nil,
			)

			assertLiveRenewalPeriod(
				t, repo, start, end,
			)
		})
	}
}

func TestLiveTerminalSecurityAllowsLegitimateTransitions(t *testing.T) {
	cases := []struct {
		from string
		to   string
	}{
		{"active", "past_due"},
		{"past_due", "active"},
		{"active", "cancelled"},
		{"cancelled", "cancelled"},
		{"canceled", "cancelled"},
		{"incomplete_expired", "incomplete_expired"},
	}

	for _, tc := range cases {
		t.Run(tc.from+"_to_"+tc.to, func(t *testing.T) {
			repo, _, _ := newLivePricedRenewalFixture(t)

			_, err := repo.db.Exec(`
                UPDATE user_subscriptions
                SET status = $1
                WHERE user_id = 900001
            `, tc.from)
			if err != nil {
				t.Fatal(err)
			}

			err = repo.UpdateUserSubscriptionStatusByStripeIDs(
				context.Background(),
				"cus_renewal",
				"sub_renewal",
				tc.to,
			)

			if err != nil {
				t.Fatalf("legitimate transition rejected: %v", err)
			}

			assertRecoverySecurityState(
				t, repo, tc.to, nil,
			)
		})
	}
}
