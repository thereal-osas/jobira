package billing

import (
	"context"
	"errors"
	"testing"
)

func TestActivationPriceSecurityCorrectPlan(t *testing.T) {
	repo := &MockRepository{
		plan: &BillingPlan{
			ID:            2,
			StripePriceID: "price_solo_monthly",
		},
	}

	plan, err := repo.GetPlanByID(
		context.Background(),
		2,
	)

	if err != nil || plan == nil {
		t.Fatalf("test plan fixture unavailable: %v", err)
	}

	if plan.StripePriceID == "" {
		t.Fatal("test plan fixture has no Stripe price")
	}

	service := NewService(
		repo, checkoutConfig(), nil, nil,
	)

	err = service.verifyPurchasedSubscriptionPrice(
		context.Background(),
		2,
		priceSecuritySubscription(
			plan.StripePriceID, 1,
		),
	)

	if err != nil {
		t.Fatalf("correct plan rejected: %v", err)
	}
}

func TestActivationPriceSecurityIncorrectPlan(t *testing.T) {
	repo := &MockRepository{
		plan: &BillingPlan{
			ID:            2,
			StripePriceID: "price_solo_monthly",
		},
	}

	plan, err := repo.GetPlanByID(
		context.Background(),
		2,
	)

	if err != nil || plan == nil {
		t.Fatalf("test plan fixture unavailable: %v", err)
	}

	service := NewService(
		repo, checkoutConfig(), nil, nil,
	)

	err = service.verifyPurchasedSubscriptionPrice(
		context.Background(),
		2,
		priceSecuritySubscription(
			plan.StripePriceID+"_incorrect",
			1,
		),
	)

	if !errors.Is(err, ErrSubscriptionPriceMismatch) {
		t.Fatalf("incorrect price not rejected: %v", err)
	}

	if repo.activateCalled || repo.replaceCalled {
		t.Fatal("incorrect price activated subscription")
	}
}

func TestActivationPriceSecurityMissingPlan(t *testing.T) {
	repo := &MockRepository{
		planErr: ErrPlanNotFound,
	}

	service := NewService(
		repo, checkoutConfig(), nil, nil,
	)

	err := service.verifyPurchasedSubscriptionPrice(
		context.Background(),
		999999,
		priceSecuritySubscription(
			"price_unknown", 1,
		),
	)

	if !errors.Is(err, ErrPlanNotFound) {
		t.Fatalf("missing plan not rejected: %v", err)
	}

	if repo.activateCalled || repo.replaceCalled {
		t.Fatal("missing plan activated subscription")
	}
}
