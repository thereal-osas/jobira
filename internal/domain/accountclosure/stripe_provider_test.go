package accountclosure

import (
	"context"
	"errors"
	"testing"

	stripe "github.com/stripe/stripe-go/v86"
)

func TestStripeClosureProviderEvidence(t *testing.T) {
	tests := []struct {
		name         string
		subscription *stripe.Subscription
		valid        bool
	}{
		{"nil_subscription", nil, false},
		{"missing_customer", &stripe.Subscription{
			ID: "sub_test",
		}, false},
		{"missing_subscription_id", &stripe.Subscription{
			Customer: &stripe.Customer{ID: "cus_test"},
		}, false},
		{"missing_customer_id", &stripe.Subscription{
			ID:       "sub_test",
			Customer: &stripe.Customer{},
		}, false},
		{"scheduled", &stripe.Subscription{
			ID:                "sub_test",
			Customer:          &stripe.Customer{ID: "cus_test"},
			Status:            stripe.SubscriptionStatusActive,
			CancelAtPeriodEnd: true,
		}, true},
		{"existing_deadline", &stripe.Subscription{
			ID:       "sub_test",
			Customer: &stripe.Customer{ID: "cus_test"},
			Status:   stripe.SubscriptionStatusActive,
			CancelAt: 1800000000,
		}, true},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			evidence, err := stripeCancellationEvidence(tc.subscription)

			if !tc.valid {
				if !errors.Is(err, ErrInvalidSubscription) {
					t.Fatalf("expected invalid subscription, got %v", err)
				}
				return
			}

			if err != nil {
				t.Fatal(err)
			}

			if evidence.SubscriptionID != tc.subscription.ID ||
				evidence.CustomerID != tc.subscription.Customer.ID ||
				evidence.Status != string(tc.subscription.Status) ||
				evidence.CancelAt != tc.subscription.CancelAt ||
				evidence.CancelAtPeriodEnd != tc.subscription.CancelAtPeriodEnd {
				t.Fatalf("incorrect provider evidence: %+v", evidence)
			}
		})
	}
}

func TestStripeClosureProviderLocalGuards(t *testing.T) {
	provider := NewStripeCancellationProvider()

	t.Run("cancelled_read_context", func(t *testing.T) {
		ctx, cancel := context.WithCancel(context.Background())
		cancel()

		_, err := provider.GetSubscription(ctx, "sub_test")
		if !errors.Is(err, context.Canceled) {
			t.Fatalf("expected context cancellation, got %v", err)
		}
	})

	t.Run("cancelled_write_context", func(t *testing.T) {
		ctx, cancel := context.WithCancel(context.Background())
		cancel()

		_, err := provider.ScheduleCancellation(
			ctx, "sub_test", "jobira-closure-sub_test",
		)

		if !errors.Is(err, context.Canceled) {
			t.Fatalf("expected context cancellation, got %v", err)
		}
	})

	t.Run("invalid_read_identity", func(t *testing.T) {
		_, err := provider.GetSubscription(
			context.Background(), "cus_test",
		)

		if !errors.Is(err, ErrInvalidSubscription) {
			t.Fatalf("expected invalid subscription, got %v", err)
		}
	})

	t.Run("invalid_write_identity", func(t *testing.T) {
		_, err := provider.ScheduleCancellation(
			context.Background(), "cus_test", "invalid",
		)

		if !errors.Is(err, ErrInvalidSubscription) {
			t.Fatalf("expected invalid subscription, got %v", err)
		}
	})

	t.Run("invalid_idempotency_key", func(t *testing.T) {
		_, err := provider.ScheduleCancellation(
			context.Background(), "sub_test", "invalid",
		)

		if err == nil {
			t.Fatal("invalid idempotency key accepted")
		}
	})

	t.Run("empty_subscription_identity", func(t *testing.T) {
		_, err := provider.GetSubscription(
			context.Background(), "sub_",
		)

		if !errors.Is(err, ErrInvalidSubscription) {
			t.Fatalf("expected invalid subscription, got %v", err)
		}
	})
}
