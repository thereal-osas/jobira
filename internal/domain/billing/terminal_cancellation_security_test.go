package billing

import (
	"errors"
	"testing"

	"github.com/stripe/stripe-go/v86"
)

func assertTerminalCancellationSecurity(
	t *testing.T,
	repo *cancellationIntegrationRepository,
) {
	t.Helper()

	if !repo.statusUpdated {
		t.Fatal("terminal cancellation did not update status")
	}

	if repo.status != "cancelled" {
		t.Fatalf("unexpected terminal status: %q", repo.status)
	}

	if repo.customerID != "cus_123" ||
		repo.subscriptionID != "sub_123" {
		t.Fatal("incorrect terminal cancellation identity")
	}

	if repo.reconciled {
		t.Fatal("terminal cancellation changed subscription plan")
	}

	if repo.priceLookupCount != 0 {
		t.Fatal("terminal cancellation depended on price lookup")
	}
}

func TestTerminalCancellationIgnoresUnavailablePricing(t *testing.T) {
	tests := []struct {
		name    string
		prepare func(*cancellationIntegrationRepository)
	}{
		{
			name:    "valid price",
			prepare: func(r *cancellationIntegrationRepository) {},
		},
		{
			name: "missing plan",
			prepare: func(r *cancellationIntegrationRepository) {
				r.planByPrice = nil
			},
		},
		{
			name: "disabled or unknown plan",
			prepare: func(r *cancellationIntegrationRepository) {
				r.priceLookupErr = ErrPlanNotFound
			},
		},
		{
			name: "price repository unavailable",
			prepare: func(r *cancellationIntegrationRepository) {
				r.priceLookupErr = errors.New("price lookup unavailable")
			},
		},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			repo := newCancellationIntegrationRepository()
			subscription := cancellationSecurityFixture()

			subscription.Status = stripe.SubscriptionStatusCanceled
			test.prepare(repo)

			err := runCancellationIntegrationWebhook(
				t, repo, subscription,
			)

			if err != nil {
				t.Fatal(err)
			}

			assertTerminalCancellationSecurity(t, repo)
		})
	}
}

func TestTerminalCancellationIgnoresMalformedItems(t *testing.T) {
	tests := []struct {
		name    string
		prepare func(*stripe.Subscription)
	}{
		{
			name: "missing items",
			prepare: func(s *stripe.Subscription) {
				s.Items = nil
			},
		},
		{
			name: "empty items",
			prepare: func(s *stripe.Subscription) {
				s.Items.Data = nil
			},
		},
		{
			name: "nil subscription item",
			prepare: func(s *stripe.Subscription) {
				s.Items.Data[0] = nil
			},
		},
		{
			name: "missing price",
			prepare: func(s *stripe.Subscription) {
				s.Items.Data[0].Price = nil
			},
		},
		{
			name: "empty price ID",
			prepare: func(s *stripe.Subscription) {
				s.Items.Data[0].Price.ID = ""
			},
		},
		{
			name: "invalid quantity",
			prepare: func(s *stripe.Subscription) {
				s.Items.Data[0].Quantity = 100
			},
		},
		{
			name: "multiple items",
			prepare: func(s *stripe.Subscription) {
				s.Items.Data = append(
					s.Items.Data,
					s.Items.Data[0],
				)
			},
		},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			repo := newCancellationIntegrationRepository()
			subscription := cancellationSecurityFixture()

			subscription.Status = stripe.SubscriptionStatusCanceled
			test.prepare(subscription)

			err := runCancellationIntegrationWebhook(
				t, repo, subscription,
			)

			if err != nil {
				t.Fatal(err)
			}

			assertTerminalCancellationSecurity(t, repo)
		})
	}
}

func TestTerminalCancellationPreservesIdentityProtection(t *testing.T) {
	t.Run("incorrect customer", func(t *testing.T) {
		repo := newCancellationIntegrationRepository()
		subscription := cancellationSecurityFixture()

		subscription.Status = stripe.SubscriptionStatusCanceled
		subscription.Customer.ID = "cus_other"

		err := runCancellationIntegrationWebhook(
			t, repo, subscription,
		)

		if !errors.Is(err, ErrWebhookInvalid) ||
			repo.statusUpdated ||
			repo.reconciled {
			t.Fatalf("incorrect customer accepted: %v", err)
		}
	})

	t.Run("incorrect subscription", func(t *testing.T) {
		repo := newCancellationIntegrationRepository()
		subscription := cancellationSecurityFixture()

		subscription.Status = stripe.SubscriptionStatusCanceled
		subscription.ID = "sub_other"

		err := runCancellationIntegrationWebhook(
			t, repo, subscription,
		)

		if !errors.Is(err, ErrWebhookInvalid) ||
			repo.statusUpdated ||
			repo.reconciled {
			t.Fatalf("incorrect subscription accepted: %v", err)
		}
	})

	t.Run("historical subscription not found", func(t *testing.T) {
		repo := newCancellationIntegrationRepository()
		subscription := cancellationSecurityFixture()

		subscription.Status = stripe.SubscriptionStatusCanceled
		repo.statusUpdateErr = ErrSubscriptionNotFound

		err := runCancellationIntegrationWebhook(
			t, repo, subscription,
		)

		if !errors.Is(err, ErrSubscriptionNotFound) {
			t.Fatalf("unexpected historical subscription result: %v", err)
		}

		assertTerminalCancellationSecurity(t, repo)
	})

	t.Run("database failure remains retryable", func(t *testing.T) {
		repo := newCancellationIntegrationRepository()
		subscription := cancellationSecurityFixture()

		subscription.Status = stripe.SubscriptionStatusCanceled

		databaseErr := errors.New("terminal status database failure")
		repo.statusUpdateErr = databaseErr

		err := runCancellationIntegrationWebhook(
			t, repo, subscription,
		)

		if !errors.Is(err, databaseErr) {
			t.Fatalf("database failure was not propagated: %v", err)
		}

		assertTerminalCancellationSecurity(t, repo)
	})
}

func TestTerminalCancellationPreservesActivePriceValidation(t *testing.T) {
	tests := []struct {
		name    string
		prepare func(
			*cancellationIntegrationRepository,
			*stripe.Subscription,
		)
	}{
		{
			name: "active subscription missing items",
			prepare: func(
				r *cancellationIntegrationRepository,
				s *stripe.Subscription,
			) {
				s.Items = nil
			},
		},
		{
			name: "active subscription unknown price",
			prepare: func(
				r *cancellationIntegrationRepository,
				s *stripe.Subscription,
			) {
				r.priceLookupErr = ErrPlanNotFound
			},
		},
		{
			name: "active subscription invalid quantity",
			prepare: func(
				r *cancellationIntegrationRepository,
				s *stripe.Subscription,
			) {
				s.Items.Data[0].Quantity = 2
			},
		},
		{
			name: "active subscription mismatched price",
			prepare: func(
				r *cancellationIntegrationRepository,
				s *stripe.Subscription,
			) {
				r.planByPrice.StripePriceID = "price_other"
			},
		},
		{
			name: "scheduled cancellation missing price",
			prepare: func(
				r *cancellationIntegrationRepository,
				s *stripe.Subscription,
			) {
				s.CancelAtPeriodEnd = true
				s.Items.Data[0].Price = nil
			},
		},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			repo := newCancellationIntegrationRepository()
			subscription := cancellationSecurityFixture()

			subscription.Status = stripe.SubscriptionStatusActive
			test.prepare(repo, subscription)

			err := runCancellationIntegrationWebhook(
				t, repo, subscription,
			)

			if err == nil {
				t.Fatal("invalid active subscription accepted")
			}

			if repo.statusUpdated || repo.reconciled {
				t.Fatal("invalid active subscription reached mutation")
			}
		})
	}
}
