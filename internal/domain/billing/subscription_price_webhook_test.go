package billing

import (
	"context"
	"errors"
	"testing"
	"time"
)

func TestWebhookPriceSecurityRejectsIncorrectCheckoutPrice(t *testing.T) {
	repo := &MockRepository{
		plan: &BillingPlan{
			ID:            2,
			StripePriceID: activationFixturePriceID,
		},
		markCompleteResult: true,
		checkoutSession: &CheckoutSessionRecord{
			UserID:               5,
			PlanID:               2,
			StripeSessionID:      "cs_123",
			StripeCustomerID:     "cus_123",
			StripeSubscriptionID: "sub_123",
		},
	}

	cfg := checkoutConfig()
	cfg.WebhookSecret = "whsec_test"

	service := NewService(repo, cfg, nil, nil)

	start := time.Now().UTC()
	end := start.AddDate(0, 1, 0)

	subscription := activationPriceFixture(start, end)
	subscription.Items.Data[0].Price.ID = "price_incorrect"

	service.subscriptionRetriever = &MockStripeSubscriptionRetriever{
		subscription: subscription,
	}

	payload := finalWebhookPayload(
		t,
		"evt_price_security_checkout",
		"checkout.session.completed",
		`{
            "id":"cs_123",
            "object":"checkout.session",
            "customer":"cus_123",
            "subscription":"sub_123",
            "metadata":{
                "user_id":"5",
                "plan_id":"2"
            }
        }`,
	)

	err := service.HandleWebhook(
		context.Background(),
		payload,
		signedStripeWebhook(
			payload,
			cfg.WebhookSecret,
		).Header,
	)

	if !errors.Is(err, ErrSubscriptionPriceMismatch) {
		t.Fatalf("expected price mismatch, got %v", err)
	}

	if repo.activateCalled || repo.replaceCalled {
		t.Fatal("incorrect checkout price granted subscription")
	}

	t.Log("Incorrect checkout price rejected")
	t.Log("Subscription activation prevented")
}

func TestWebhookPriceSecurityRejectsIncorrectInvoicePrice(t *testing.T) {
	repo := &MockRepository{
		planByPrice: &BillingPlan{ID: 13, StripePriceID: activationFixturePriceID},
		plan: &BillingPlan{
			ID:            13,
			StripePriceID: activationFixturePriceID,
		},
		updateRenewalErr: ErrSubscriptionNotFound,
		checkoutSession: &CheckoutSessionRecord{
			UserID:               19,
			PlanID:               13,
			StripeSessionID:      "cs_123",
			StripeCustomerID:     "cus_123",
			StripeSubscriptionID: "sub_123",
		},
	}

	cfg := checkoutConfig()
	cfg.WebhookSecret = "whsec_test"

	service := NewService(repo, cfg, nil, nil)

	start := time.Now().UTC()
	end := start.AddDate(0, 1, 0)

	subscription := activationPriceFixture(start, end)
	subscription.Items.Data[0].Price.ID = "price_incorrect"

	service.subscriptionRetriever = &MockStripeSubscriptionRetriever{
		subscription: subscription,
	}

	payload := finalWebhookPayload(
		t,
		"evt_price_security_invoice",
		"invoice.paid",
		`{
            "id":"in_123",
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

	err := service.HandleWebhook(
		context.Background(),
		payload,
		signedStripeWebhook(
			payload,
			cfg.WebhookSecret,
		).Header,
	)

	if !errors.Is(err, ErrSubscriptionPriceMismatch) {
		t.Fatalf("expected price mismatch, got %v", err)
	}

	if repo.getCheckoutSessionCalled {
		t.Fatal("incorrect price reached checkout fallback")
	}

	if repo.getCheckoutByCustomerCalled {
		t.Fatal("incorrect price reached customer fallback")
	}

	if repo.pricedRenewalCalled {
		t.Fatal("incorrect price reached atomic renewal")
	}

	if repo.activateCalled || repo.replaceCalled {
		t.Fatal("incorrect price reached subscription activation")
	}

	if repo.activateCalled || repo.replaceCalled {
		t.Fatal("incorrect invoice price granted subscription")
	}

	t.Log("Incorrect invoice price rejected")
	t.Log("Fallback activation prevented")
}

func TestWebhookPriceSecurityRejectsIncorrectQuantity(t *testing.T) {
	repo := &MockRepository{
		plan: &BillingPlan{
			ID:            2,
			StripePriceID: activationFixturePriceID,
		},
		markCompleteResult: true,
		checkoutSession: &CheckoutSessionRecord{
			UserID:               5,
			PlanID:               2,
			StripeSessionID:      "cs_123",
			StripeCustomerID:     "cus_123",
			StripeSubscriptionID: "sub_123",
		},
	}

	cfg := checkoutConfig()
	cfg.WebhookSecret = "whsec_test"

	service := NewService(repo, cfg, nil, nil)

	start := time.Now().UTC()
	end := start.AddDate(0, 1, 0)

	subscription := activationPriceFixture(start, end)
	subscription.Items.Data[0].Quantity = 2

	service.subscriptionRetriever = &MockStripeSubscriptionRetriever{
		subscription: subscription,
	}

	payload := finalWebhookPayload(
		t,
		"evt_price_security_quantity",
		"checkout.session.completed",
		`{
            "id":"cs_123",
            "object":"checkout.session",
            "customer":"cus_123",
            "subscription":"sub_123",
            "metadata":{
                "user_id":"5",
                "plan_id":"2"
            }
        }`,
	)

	err := service.HandleWebhook(
		context.Background(),
		payload,
		signedStripeWebhook(
			payload,
			cfg.WebhookSecret,
		).Header,
	)

	if !errors.Is(err, ErrSubscriptionPriceMismatch) {
		t.Fatalf("expected quantity rejection, got %v", err)
	}

	if repo.activateCalled || repo.replaceCalled {
		t.Fatal("incorrect quantity granted subscription")
	}

	t.Log("Incorrect subscription quantity rejected")
	t.Log("Subscription activation prevented")
}
