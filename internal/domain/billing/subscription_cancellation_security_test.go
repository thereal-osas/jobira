package billing

import (
	"testing"
	"time"

	"github.com/stripe/stripe-go/v86"
)

func cancellationSecurityFixture() *stripe.Subscription {
	start := time.Date(
		2026, 11, 25, 12, 0, 0, 0, time.UTC,
	)

	return activationPriceFixture(
		start,
		start.AddDate(0, 1, 0),
	)
}

func TestCancellationSecurityNormalisesStatus(t *testing.T) {
	tests := []struct {
		stripeStatus string
		expected     string
	}{
		{"active", "active"},
		{"trialing", "trialing"},
		{"past_due", "past_due"},
		{"unpaid", "unpaid"},
		{"incomplete", "incomplete"},
		{"incomplete_expired", "incomplete_expired"},
		{"paused", "paused"},
		{"canceled", "cancelled"},
	}

	for _, test := range tests {
		t.Run(test.stripeStatus, func(t *testing.T) {
			subscription := cancellationSecurityFixture()

			subscription.Status =
				stripe.SubscriptionStatus(test.stripeStatus)

			status, cancelAt, err :=
				resolveSubscriptionCancellation(subscription)

			if err != nil {
				t.Fatal(err)
			}

			if status != test.expected {
				t.Fatalf(
					"expected %q, got %q",
					test.expected,
					status,
				)
			}

			if cancelAt != nil {
				t.Fatal("unexpected cancellation deadline")
			}
		})
	}
}

func TestCancellationSecurityScheduledDeadlines(t *testing.T) {
	tests := []struct {
		name              string
		explicitOffset    time.Duration
		explicitDeadline  bool
		cancelAtPeriodEnd bool
		expectedOffset    time.Duration
	}{
		{
			name:             "explicit cancellation date",
			explicitOffset:   -48 * time.Hour,
			explicitDeadline: true,
			expectedOffset:   -48 * time.Hour,
		},
		{
			name:              "cancel at billing period end",
			cancelAtPeriodEnd: true,
		},
		{
			name:              "earlier explicit deadline wins",
			explicitOffset:    -24 * time.Hour,
			explicitDeadline:  true,
			cancelAtPeriodEnd: true,
			expectedOffset:    -24 * time.Hour,
		},
		{
			name:              "later explicit deadline cannot extend period",
			explicitOffset:    24 * time.Hour,
			explicitDeadline:  true,
			cancelAtPeriodEnd: true,
		},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			subscription := cancellationSecurityFixture()

			_, periodEnd, err := subscriptionPeriod(
				subscription,
			)

			if err != nil {
				t.Fatal(err)
			}

			subscription.CancelAtPeriodEnd =
				test.cancelAtPeriodEnd

			if test.explicitDeadline {
				subscription.CancelAt = periodEnd.Add(
					test.explicitOffset,
				).Unix()
			}

			status, cancelAt, err :=
				resolveSubscriptionCancellation(subscription)

			if err != nil {
				t.Fatal(err)
			}

			if status != "active" {
				t.Fatal("scheduled cancellation removed active status")
			}

			expected := periodEnd.Add(test.expectedOffset)

			if cancelAt == nil || !cancelAt.Equal(expected) {
				t.Fatalf(
					"expected deadline %v, got %v",
					expected,
					cancelAt,
				)
			}
		})
	}
}

func TestCancellationSecurityResumption(t *testing.T) {
	t.Run("resumed subscription clears deadline", func(t *testing.T) {
		subscription := cancellationSecurityFixture()

		subscription.CancelAtPeriodEnd = true

		_, deadline, err :=
			resolveSubscriptionCancellation(subscription)

		if err != nil || deadline == nil {
			t.Fatal("expected scheduled cancellation")
		}

		subscription.CancelAtPeriodEnd = false
		subscription.CancelAt = 0

		status, deadline, err :=
			resolveSubscriptionCancellation(subscription)

		if err != nil {
			t.Fatal(err)
		}

		if status != "active" || deadline != nil {
			t.Fatal("resumption did not clear cancellation")
		}
	})

	t.Run("immediate cancellation is terminal", func(t *testing.T) {
		subscription := cancellationSecurityFixture()

		subscription.Status = stripe.SubscriptionStatusCanceled
		subscription.CancelAtPeriodEnd = true
		subscription.CancelAt = time.Now().Add(time.Hour).Unix()

		status, deadline, err :=
			resolveSubscriptionCancellation(subscription)

		if err != nil {
			t.Fatal(err)
		}

		if status != "cancelled" || deadline != nil {
			t.Fatal("cancelled subscription retained scheduled state")
		}
	})
}

func TestCancellationSecurityRejectsInvalidStates(t *testing.T) {
	t.Run("nil subscription", func(t *testing.T) {
		_, _, err := resolveSubscriptionCancellation(nil)

		if err == nil {
			t.Fatal("nil subscription accepted")
		}
	})

	t.Run("unknown status", func(t *testing.T) {
		subscription := cancellationSecurityFixture()
		subscription.Status = stripe.SubscriptionStatus("unknown")

		_, _, err :=
			resolveSubscriptionCancellation(subscription)

		if err == nil {
			t.Fatal("unknown status accepted")
		}
	})

	t.Run("negative cancellation timestamp", func(t *testing.T) {
		subscription := cancellationSecurityFixture()
		subscription.CancelAt = -1

		_, _, err :=
			resolveSubscriptionCancellation(subscription)

		if err == nil {
			t.Fatal("invalid cancellation timestamp accepted")
		}
	})

	t.Run("scheduled cancellation without billing period", func(t *testing.T) {
		subscription := cancellationSecurityFixture()
		subscription.CancelAtPeriodEnd = true
		subscription.Items = nil

		_, _, err :=
			resolveSubscriptionCancellation(subscription)

		if err == nil {
			t.Fatal("missing billing period accepted")
		}
	})
}
