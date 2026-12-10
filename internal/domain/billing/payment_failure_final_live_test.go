package billing

import (
	"context"
	"database/sql"
	"errors"
	"testing"
	"time"
)

func setFinalPaymentFailureDeadline(
	t *testing.T,
	repo *SQLRepository,
	deadline time.Time,
) {
	t.Helper()

	result, err := repo.db.Exec(`
        UPDATE user_subscriptions
        SET cancel_at = $1
        WHERE user_id = $2
    `, deadline, uint(900001))

	if err != nil {
		t.Fatal(err)
	}

	affected, err := result.RowsAffected()

	if err != nil || affected != 1 {
		t.Fatalf("deadline fixture failed: rows=%d err=%v", affected, err)
	}
}

func assertFinalPaymentFailureState(
	t *testing.T,
	repo *SQLRepository,
	expectedStatus string,
	expectedDeadline *time.Time,
	expectedStart time.Time,
	expectedEnd time.Time,
) {
	t.Helper()

	var status string
	var subscriptionID string
	var planID uint
	var deadline sql.NullTime
	var start, end time.Time

	err := repo.db.QueryRow(`
        SELECT
            status,
            stripe_subscription_id,
            plan_id,
            cancel_at,
            current_period_start,
            current_period_end
        FROM user_subscriptions
        WHERE user_id = $1
    `, uint(900001)).Scan(
		&status,
		&subscriptionID,
		&planID,
		&deadline,
		&start,
		&end,
	)

	if err != nil {
		t.Fatal(err)
	}

	if status != expectedStatus {
		t.Fatalf("expected status %q, got %q", expectedStatus, status)
	}

	if subscriptionID != "sub_renewal" || planID != 2 {
		t.Fatal("subscription identity or plan changed unexpectedly")
	}

	if expectedDeadline == nil {
		if deadline.Valid {
			t.Fatalf("unexpected cancellation deadline: %v", deadline.Time)
		}
	} else {
		if !deadline.Valid || !deadline.Time.Equal(*expectedDeadline) {
			t.Fatalf(
				"expected deadline %v, got %v",
				*expectedDeadline,
				deadline,
			)
		}
	}

	if !start.Equal(expectedStart) || !end.Equal(expectedEnd) {
		t.Fatal("payment status update changed billing periods")
	}
}

func TestLivePaymentFailurePreservesCancellation(t *testing.T) {
	repo, start, end := newLiveRenewalFixture(t)

	deadline := end.Add(-24 * time.Hour)

	setFinalPaymentFailureDeadline(t, repo, deadline)

	err := repo.UpdateUserSubscriptionStatusByStripeIDs(
		context.Background(),
		"cus_renewal",
		"sub_renewal",
		"past_due",
	)

	if err != nil {
		t.Fatal(err)
	}

	assertFinalPaymentFailureState(
		t, repo, "past_due", &deadline, start, end,
	)
}

func TestLivePaymentFailureWithoutCancellation(t *testing.T) {
	repo, start, end := newLiveRenewalFixture(t)

	err := repo.UpdateUserSubscriptionStatusByStripeIDs(
		context.Background(),
		"cus_renewal",
		"sub_renewal",
		"past_due",
	)

	if err != nil {
		t.Fatal(err)
	}

	assertFinalPaymentFailureState(
		t, repo, "past_due", nil, start, end,
	)
}

func TestLivePaymentFailureTerminalCancellation(t *testing.T) {
	for _, status := range []string{"cancelled", "canceled"} {
		t.Run(status, func(t *testing.T) {
			repo, start, end := newLiveRenewalFixture(t)

			deadline := end.Add(-24 * time.Hour)

			setFinalPaymentFailureDeadline(t, repo, deadline)

			err := repo.UpdateUserSubscriptionStatusByStripeIDs(
				context.Background(),
				"cus_renewal",
				"sub_renewal",
				status,
			)

			if err != nil {
				t.Fatal(err)
			}

			assertFinalPaymentFailureState(
				t, repo, status, nil, start, end,
			)
		})
	}
}

func TestLivePaymentFailureIdentityProtection(t *testing.T) {
	tests := []struct {
		name           string
		customerID     string
		subscriptionID string
	}{
		{
			name:           "incorrect customer",
			customerID:     "cus_other",
			subscriptionID: "sub_renewal",
		},
		{
			name:           "incorrect subscription",
			customerID:     "cus_renewal",
			subscriptionID: "sub_other",
		},
		{
			name:           "unknown customer",
			customerID:     "cus_nonexistent",
			subscriptionID: "sub_renewal",
		},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			repo, start, end := newLiveRenewalFixture(t)

			deadline := end.Add(-24 * time.Hour)

			setFinalPaymentFailureDeadline(t, repo, deadline)

			err := repo.UpdateUserSubscriptionStatusByStripeIDs(
				context.Background(),
				test.customerID,
				test.subscriptionID,
				"past_due",
			)

			if !errors.Is(err, ErrSubscriptionNotFound) {
				t.Fatalf("expected identity rejection, got %v", err)
			}

			assertFinalPaymentFailureState(
				t, repo, "active", &deadline, start, end,
			)
		})
	}
}
