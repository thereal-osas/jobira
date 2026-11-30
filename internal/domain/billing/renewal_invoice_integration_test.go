package billing

import (
	"context"
	"errors"
	"testing"
	"time"
)

func runPricedInvoiceWebhook(
	t *testing.T,
	repo *MockRepository,
) error {
	t.Helper()

	start := time.Date(
		2026, 11, 25, 12, 0, 0, 0, time.UTC,
	)

	end := start.AddDate(0, 1, 0)

	cfg := checkoutConfig()
	cfg.WebhookSecret = "whsec_test"

	service := NewService(repo, cfg, nil, nil)

	service.subscriptionRetriever =
		&MockStripeSubscriptionRetriever{
			subscription: activationPriceFixture(
				start,
				end,
			),
		}

	payload := stripeEventPayload(
		"invoice.paid",
		`{
            "id":"in_priced_renewal",
            "object":"invoice",
            "customer":"cus_123",
            "parent":{
                "type":"subscription_details",
                "subscription_details":{
                    "subscription":"sub_123"
                }
            }
        }`,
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

func TestPricedInvoiceValidRenewal(t *testing.T) {
	repo := &MockRepository{
		planByPrice: &BillingPlan{
			ID:            3,
			StripePriceID: activationFixturePriceID,
		},
	}

	err := runPricedInvoiceWebhook(t, repo)

	if err != nil {
		t.Fatal(err)
	}

	if !repo.pricedRenewalCalled {
		t.Fatal("atomic priced renewal was not called")
	}

	if repo.pricedRenewalPlanID != 3 {
		t.Fatal("incorrect renewal plan")
	}

	if repo.pricedRenewalPriceID != activationFixturePriceID {
		t.Fatal("incorrect Stripe renewal price")
	}

	if repo.getCheckoutSessionCalled || repo.activateCalled {
		t.Fatal("successful renewal triggered fallback")
	}
}

func TestPricedInvoiceRejectsUnknownPrice(t *testing.T) {
	repo := &MockRepository{
		planByPriceErr: ErrPlanNotFound,
	}

	err := runPricedInvoiceWebhook(t, repo)

	if !errors.Is(err, ErrPlanNotFound) {
		t.Fatalf("expected unknown plan error, got %v", err)
	}

	if repo.pricedRenewalCalled ||
		repo.getCheckoutSessionCalled ||
		repo.activateCalled {
		t.Fatal("unknown price reached subscription mutation")
	}
}

func TestPricedInvoiceBlocksUnsafeFallback(t *testing.T) {
	databaseErr := errors.New("database failure")

	tests := []struct {
		name       string
		renewalErr error
		wantErr    error
	}{
		{
			name:       "price mismatch",
			renewalErr: ErrSubscriptionPriceMismatch,
			wantErr:    ErrSubscriptionPriceMismatch,
		},
		{
			name:       "stale billing period",
			renewalErr: ErrStaleSubscriptionPeriod,
		},
		{
			name:       "database failure",
			renewalErr: databaseErr,
			wantErr:    databaseErr,
		},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			repo := &MockRepository{
				planByPrice: &BillingPlan{
					ID:            3,
					StripePriceID: activationFixturePriceID,
				},
				updateRenewalErr: test.renewalErr,
			}

			err := runPricedInvoiceWebhook(t, repo)

			if !errors.Is(err, test.wantErr) {
				t.Fatalf(
					"expected %v, got %v",
					test.wantErr,
					err,
				)
			}

			if !repo.pricedRenewalCalled {
				t.Fatal("expected atomic renewal attempt")
			}

			if repo.getCheckoutSessionCalled ||
				repo.getCheckoutByCustomerCalled ||
				repo.activateCalled {
				t.Fatal("unsafe fallback activation attempted")
			}
		})
	}
}

func TestPricedInvoiceAllowsVerifiedFallback(t *testing.T) {
	plan := &BillingPlan{
		ID:            13,
		StripePriceID: activationFixturePriceID,
	}

	repo := &MockRepository{
		plan:             plan,
		planByPrice:      plan,
		updateRenewalErr: ErrSubscriptionNotFound,
		checkoutSession: &CheckoutSessionRecord{
			UserID:               19,
			PlanID:               13,
			StripeSessionID:      "cs_123",
			StripeCustomerID:     "cus_123",
			StripeSubscriptionID: "sub_123",
		},
	}

	err := runPricedInvoiceWebhook(t, repo)

	if err != nil {
		t.Fatal(err)
	}

	if !repo.pricedRenewalCalled {
		t.Fatal("expected atomic renewal attempt")
	}

	if !repo.getCheckoutSessionCalled {
		t.Fatal("expected exact subscription checkout lookup")
	}

	if repo.getCheckoutByCustomerCalled {
		t.Fatal("unsafe customer-only fallback attempted")
	}

	if !repo.activateCalled {
		t.Fatal("verified fallback did not activate")
	}

	if repo.activatedUserID != 19 ||
		repo.activatedPlanID != 13 ||
		repo.activatedSubID != "sub_123" {
		t.Fatal("incorrect fallback subscription identity")
	}
}
