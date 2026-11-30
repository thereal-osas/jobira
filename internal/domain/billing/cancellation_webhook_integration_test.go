package billing

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/stripe/stripe-go/v86"
)

type cancellationIntegrationRetriever struct {
	subscription *stripe.Subscription
}

func (r *cancellationIntegrationRetriever) Get(
	subscriptionID string,
) (*stripe.Subscription, error) {
	return r.subscription, nil
}

type cancellationIntegrationRepository struct {
	MockRepository

	reconciled       bool
	statusUpdated    bool
	statusUpdateErr  error
	priceLookupCount int
	priceLookupErr   error
	customerID       string
	subscriptionID   string
	status           string
	cancelAt         *time.Time
	planID           uint
	reconcileErr     error
}

func (r *cancellationIntegrationRepository) ReconcileUserSubscriptionByStripeIDs(
	ctx context.Context,
	stripeCustomerID string,
	stripeSubscriptionID string,
	status string,
	cancelAt *time.Time,
	planID uint,
) error {
	r.reconciled = true
	r.customerID = stripeCustomerID
	r.subscriptionID = stripeSubscriptionID
	r.status = status
	r.cancelAt = cancelAt
	r.planID = planID

	return r.reconcileErr
}

func newCancellationIntegrationRepository() *cancellationIntegrationRepository {
	return &cancellationIntegrationRepository{
		MockRepository: MockRepository{
			planByPrice: &BillingPlan{
				ID:            2,
				StripePriceID: activationFixturePriceID,
			},
		},
	}
}

func runCancellationIntegrationWebhook(
	t *testing.T,
	repo *cancellationIntegrationRepository,
	subscription *stripe.Subscription,
) error {
	t.Helper()

	cfg := checkoutConfig()
	cfg.WebhookSecret = "whsec_test"

	service := NewService(repo, cfg, nil, nil)

	service.subscriptionRetriever =
		&cancellationIntegrationRetriever{
			subscription: subscription,
		}

	payload := stripeEventPayload(
		"customer.subscription.updated",
		`{"id":"sub_123","object":"subscription","customer":"cus_123","status":"active"}`,
	)

	return service.HandleWebhook(
		context.Background(),
		payload,
		signedStripeWebhook(
			payload,
			cfg.WebhookSecret,
		).Header,
	)
}

func assertCancellationIntegrationIdentity(
	t *testing.T,
	repo *cancellationIntegrationRepository,
) {
	t.Helper()

	if !repo.reconciled {
		t.Fatal("subscription reconciliation was not called")
	}

	if repo.customerID != "cus_123" {
		t.Fatal("incorrect Stripe customer")
	}

	if repo.subscriptionID != "sub_123" {
		t.Fatal("incorrect Stripe subscription")
	}

	if repo.planID != 2 {
		t.Fatal("incorrect subscription plan")
	}
}

func TestCancellationWebhookScheduledDeadline(t *testing.T) {
	tests := []struct {
		name      string
		periodEnd bool
		explicit  bool
	}{
		{"cancel at period end", true, false},
		{"explicit cancellation deadline", false, true},
		{"both cancellation fields", true, true},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			repo := newCancellationIntegrationRepository()
			subscription := cancellationSecurityFixture()

			_, expected, err := subscriptionPeriod(
				subscription,
			)

			if err != nil {
				t.Fatal(err)
			}

			subscription.CancelAtPeriodEnd = test.periodEnd

			if test.explicit {
				expected = expected.Add(-24 * time.Hour)
				subscription.CancelAt = expected.Unix()
			}

			err = runCancellationIntegrationWebhook(
				t, repo, subscription,
			)

			if err != nil {
				t.Fatal(err)
			}

			assertCancellationIntegrationIdentity(t, repo)

			if repo.status != "active" {
				t.Fatal("scheduled cancellation removed active status")
			}

			if repo.cancelAt == nil ||
				!repo.cancelAt.Equal(expected) {
				t.Fatalf(
					"expected deadline %v, got %v",
					expected,
					repo.cancelAt,
				)
			}

			t.Log("Correct cancellation deadline passed to repository")
		})
	}
}

func TestCancellationWebhookResumption(t *testing.T) {
	repo := newCancellationIntegrationRepository()
	subscription := cancellationSecurityFixture()

	subscription.CancelAtPeriodEnd = true

	err := runCancellationIntegrationWebhook(
		t, repo, subscription,
	)

	if err != nil {
		t.Fatal(err)
	}

	if repo.cancelAt == nil {
		t.Fatal("scheduled deadline was not reconciled")
	}

	subscription.CancelAtPeriodEnd = false
	subscription.CancelAt = 0
	repo.reconciled = false

	err = runCancellationIntegrationWebhook(
		t, repo, subscription,
	)

	if err != nil {
		t.Fatal(err)
	}

	assertCancellationIntegrationIdentity(t, repo)

	if repo.status != "active" || repo.cancelAt != nil {
		t.Fatal("resumption did not clear cancellation deadline")
	}

	t.Log("Resumption restored normal active subscription state")
}

func TestCancellationWebhookImmediateCancellation(t *testing.T) {
	repo := newCancellationIntegrationRepository()
	subscription := cancellationSecurityFixture()

	subscription.Status = stripe.SubscriptionStatusCanceled
	subscription.CancelAtPeriodEnd = true
	subscription.CancelAt = time.Now().Add(time.Hour).Unix()

	err := runCancellationIntegrationWebhook(
		t, repo, subscription,
	)

	if err != nil {
		t.Fatal(err)
	}

	if !repo.statusUpdated {
		t.Fatal("terminal status update was not called")
	}

	if repo.customerID != "cus_123" ||
		repo.subscriptionID != "sub_123" {
		t.Fatal("incorrect terminal cancellation identity")
	}

	if repo.reconciled || repo.priceLookupCount != 0 {
		t.Fatal("terminal cancellation attempted plan reconciliation")
	}

	if repo.status != "cancelled" {
		t.Fatalf(
			"expected cancelled status, got %q",
			repo.status,
		)
	}

	if repo.cancelAt != nil {
		t.Fatal("cancelled subscription retained scheduled deadline")
	}

	t.Log("Immediate cancellation normalised correctly")
}

func TestCancellationWebhookRejectsUnsafeState(t *testing.T) {
	t.Run("unknown Stripe status", func(t *testing.T) {
		repo := newCancellationIntegrationRepository()
		subscription := cancellationSecurityFixture()

		subscription.Status = stripe.SubscriptionStatus("unknown")

		err := runCancellationIntegrationWebhook(
			t, repo, subscription,
		)

		if !errors.Is(err, ErrWebhookInvalid) {
			t.Fatalf("expected invalid webhook error, got %v", err)
		}

		if repo.reconciled {
			t.Fatal("unknown status reached database reconciliation")
		}
	})

	t.Run("invalid cancellation timestamp", func(t *testing.T) {
		repo := newCancellationIntegrationRepository()
		subscription := cancellationSecurityFixture()

		subscription.CancelAt = -1

		err := runCancellationIntegrationWebhook(
			t, repo, subscription,
		)

		if err == nil || repo.reconciled {
			t.Fatal("invalid cancellation timestamp accepted")
		}
	})

	t.Run("missing scheduled billing period", func(t *testing.T) {
		repo := newCancellationIntegrationRepository()
		subscription := cancellationSecurityFixture()

		subscription.CancelAtPeriodEnd = true
		subscription.Items = nil

		err := runCancellationIntegrationWebhook(
			t, repo, subscription,
		)

		if err == nil || repo.reconciled {
			t.Fatal("invalid billing period accepted")
		}
	})

	t.Run("incorrect Stripe customer", func(t *testing.T) {
		repo := newCancellationIntegrationRepository()
		subscription := cancellationSecurityFixture()

		subscription.Customer = &stripe.Customer{
			ID: "cus_other",
		}

		err := runCancellationIntegrationWebhook(
			t, repo, subscription,
		)

		if !errors.Is(err, ErrWebhookInvalid) || repo.reconciled {
			t.Fatal("incorrect Stripe customer accepted")
		}
	})

	t.Run("repository failure remains retryable", func(t *testing.T) {
		repo := newCancellationIntegrationRepository()
		subscription := cancellationSecurityFixture()

		databaseErr := errors.New("database unavailable")
		repo.reconcileErr = databaseErr

		err := runCancellationIntegrationWebhook(
			t, repo, subscription,
		)

		if !errors.Is(err, databaseErr) {
			t.Fatalf("database failure was not propagated: %v", err)
		}
	})
}

func (r *cancellationIntegrationRepository) UpdateUserSubscriptionStatusByStripeIDs(
	ctx context.Context,
	stripeCustomerID string,
	stripeSubscriptionID string,
	status string,
) error {
	r.statusUpdated = true
	r.customerID = stripeCustomerID
	r.subscriptionID = stripeSubscriptionID
	r.status = status

	return r.statusUpdateErr
}

func (r *cancellationIntegrationRepository) GetPlanByStripePriceID(
	ctx context.Context,
	stripePriceID string,
) (*BillingPlan, error) {
	r.priceLookupCount++

	if r.priceLookupErr != nil {
		return nil, r.priceLookupErr
	}

	return r.MockRepository.GetPlanByStripePriceID(
		ctx,
		stripePriceID,
	)
}
