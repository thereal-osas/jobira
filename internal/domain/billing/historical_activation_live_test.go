package billing

import (
	"context"
	"errors"
	"testing"
	"time"
)

func seedHistoricalActivationCheckout(
	t *testing.T,
	repo *SQLRepository,
	id int64,
	planID uint,
	subscriptionID string,
	status string,
) {
	t.Helper()

	_, err := repo.db.Exec(`
        INSERT INTO billing_checkout_sessions (
            id,
            user_id,
            plan_id,
            stripe_session_id,
            stripe_customer_id,
            stripe_subscription_id,
            status
        )
        VALUES ($1, 900001, $2, $3, 'cus_renewal', $4, $5)
    `,
		id,
		planID,
		"cs_"+subscriptionID,
		subscriptionID,
		status,
	)

	if err != nil {
		t.Fatal(err)
	}
}

func assertHistoricalActivationIdentity(
	t *testing.T,
	repo *SQLRepository,
	expected string,
) {
	t.Helper()

	var actual string

	err := repo.db.QueryRow(`
        SELECT stripe_subscription_id
        FROM user_subscriptions
        WHERE user_id = 900001
    `).Scan(&actual)

	if err != nil {
		t.Fatal(err)
	}

	if actual != expected {
		t.Fatalf(
			"expected subscription %q, got %q",
			expected,
			actual,
		)
	}
}

func setHistoricalActivationStatus(
	t *testing.T,
	repo *SQLRepository,
	status string,
	deadline time.Time,
) {
	t.Helper()

	_, err := repo.db.Exec(`
        UPDATE user_subscriptions
        SET status = $1,
            cancel_at = $2
        WHERE user_id = 900001
    `, status, deadline)

	if err != nil {
		t.Fatal(err)
	}
}

func TestLiveHistoricalActivationRejectsOlderCheckout(t *testing.T) {
	for _, status := range []string{
		"cancelled",
		"canceled",
		"expired",
	} {
		t.Run(status, func(t *testing.T) {
			repo, start, end := newLiveCheckoutReplayFixture(t)

			deadline := end.Add(-24 * time.Hour)

			seedHistoricalActivationCheckout(
				t, repo, 900002, 2,
				"sub_renewal", "completed",
			)

			seedHistoricalActivationCheckout(
				t, repo, 900001, 3,
				"sub_historical", "completed",
			)

			setHistoricalActivationStatus(
				t, repo, status, deadline,
			)

			err := repo.ActivateUserSubscription(
				context.Background(),
				900001,
				3,
				"sub_historical",
				end,
				end.AddDate(1, 0, 0),
			)

			if !errors.Is(err, ErrSubscriptionNotFound) {
				t.Fatalf("expected historical rejection, got %v", err)
			}

			assertHistoricalActivationIdentity(
				t, repo, "sub_renewal",
			)

			assertCheckoutReplayPlan(t, repo, 2)
			assertLiveRenewalPeriod(t, repo, start, end)

			assertRecoverySecurityState(
				t, repo, status, &deadline,
			)
		})
	}
}

func TestLiveHistoricalActivationAllowsNewerCheckout(t *testing.T) {
	for _, status := range []string{
		"cancelled",
		"canceled",
		"expired",
	} {
		t.Run(status, func(t *testing.T) {
			repo, _, end := newLiveCheckoutReplayFixture(t)

			deadline := end.Add(-24 * time.Hour)

			seedHistoricalActivationCheckout(
				t, repo, 900001, 2,
				"sub_renewal", "completed",
			)

			seedHistoricalActivationCheckout(
				t, repo, 900002, 3,
				"sub_newer", "completed",
			)

			setHistoricalActivationStatus(
				t, repo, status, deadline,
			)

			nextStart := end
			nextEnd := end.AddDate(1, 0, 0)

			err := repo.ActivateUserSubscription(
				context.Background(),
				900001,
				3,
				"sub_newer",
				nextStart,
				nextEnd,
			)

			if err != nil {
				t.Fatal(err)
			}

			assertHistoricalActivationIdentity(
				t, repo, "sub_newer",
			)

			assertCheckoutReplayPlan(t, repo, 3)

			assertLiveRenewalPeriod(
				t, repo, nextStart, nextEnd,
			)

			assertRecoverySecurityState(
				t, repo, "active", nil,
			)
		})
	}
}

func TestLiveHistoricalActivationRejectsMissingEvidence(t *testing.T) {
	for _, scenario := range []string{
		"missing_incoming",
		"missing_existing",
		"missing_both",
	} {
		t.Run(scenario, func(t *testing.T) {
			repo, start, end := newLiveCheckoutReplayFixture(t)

			deadline := end.Add(-24 * time.Hour)

			if scenario == "missing_incoming" {
				seedHistoricalActivationCheckout(
					t, repo, 900001, 2,
					"sub_renewal", "completed",
				)
			}

			if scenario == "missing_existing" {
				seedHistoricalActivationCheckout(
					t, repo, 900002, 3,
					"sub_newer", "completed",
				)
			}

			setHistoricalActivationStatus(
				t, repo, "cancelled", deadline,
			)

			err := repo.ActivateUserSubscription(
				context.Background(),
				900001,
				3,
				"sub_newer",
				end,
				end.AddDate(1, 0, 0),
			)

			if !errors.Is(err, ErrSubscriptionNotFound) {
				t.Fatalf("expected missing evidence rejection, got %v", err)
			}

			assertHistoricalActivationIdentity(
				t, repo, "sub_renewal",
			)

			assertCheckoutReplayPlan(t, repo, 2)
			assertLiveRenewalPeriod(t, repo, start, end)

			assertRecoverySecurityState(
				t, repo, "cancelled", &deadline,
			)
		})
	}
}

func TestLiveHistoricalActivationRejectsUnsafeCheckout(t *testing.T) {
	scenarios := []struct {
		name   string
		status string
		planID uint
	}{
		{"created_checkout", "created", 3},
		{"expired_checkout", "expired", 3},
		{"wrong_plan", "completed", 2},
	}

	for _, scenario := range scenarios {
		t.Run(scenario.name, func(t *testing.T) {
			repo, start, end := newLiveCheckoutReplayFixture(t)

			deadline := end.Add(-24 * time.Hour)

			seedHistoricalActivationCheckout(
				t, repo, 900001, 2,
				"sub_renewal", "completed",
			)

			seedHistoricalActivationCheckout(
				t, repo, 900002, scenario.planID,
				"sub_newer", scenario.status,
			)

			setHistoricalActivationStatus(
				t, repo, "cancelled", deadline,
			)

			err := repo.ActivateUserSubscription(
				context.Background(),
				900001,
				3,
				"sub_newer",
				end,
				end.AddDate(1, 0, 0),
			)

			if !errors.Is(err, ErrSubscriptionNotFound) {
				t.Fatalf("expected unsafe checkout rejection, got %v", err)
			}

			assertHistoricalActivationIdentity(
				t, repo, "sub_renewal",
			)

			assertCheckoutReplayPlan(t, repo, 2)
			assertLiveRenewalPeriod(t, repo, start, end)

			assertRecoverySecurityState(
				t, repo, "cancelled", &deadline,
			)
		})
	}
}
