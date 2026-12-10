package billing

import (
	"context"
	"errors"
	"testing"

	"github.com/stripe/stripe-go/v86"
)

type renewalPriceTestRepository struct {
	MockRepository
	resolvedPlan   *BillingPlan
	lookupErr      error
	requestedPrice string
	lookupCount    int
}

func (r *renewalPriceTestRepository) GetPlanByStripePriceID(
	ctx context.Context,
	priceID string,
) (*BillingPlan, error) {
	r.requestedPrice = priceID
	r.lookupCount++
	return r.resolvedPlan, r.lookupErr
}

func TestRenewalPriceSecurityRejectsMalformedItems(t *testing.T) {
	repo := &renewalPriceTestRepository{}
	service := NewService(repo, checkoutConfig(), nil, nil)

	tests := []struct {
		name         string
		subscription *stripe.Subscription
	}{
		{
			name:         "nil subscription",
			subscription: nil,
		},
		{
			name:         "missing items",
			subscription: &stripe.Subscription{},
		},
		{
			name:         "missing price ID",
			subscription: priceSecuritySubscription("", 1),
		},
		{
			name:         "zero quantity",
			subscription: priceSecuritySubscription("price_valid", 0),
		},
		{
			name:         "multiple quantity",
			subscription: priceSecuritySubscription("price_valid", 2),
		},
		{
			name:         "negative quantity",
			subscription: priceSecuritySubscription("price_valid", -1),
		},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			plan, err := service.resolveRenewalPlan(
				context.Background(),
				test.subscription,
			)

			if !errors.Is(err, ErrSubscriptionPriceMismatch) {
				t.Fatalf("expected price mismatch, got %v", err)
			}

			if plan != nil {
				t.Fatal("invalid subscription returned a plan")
			}
		})
	}

	if repo.lookupCount != 0 {
		t.Fatal("invalid items reached the plan repository")
	}
}

func TestRenewalPriceSecurityRejectsUnknownPlans(t *testing.T) {
	tests := []struct {
		name      string
		plan      *BillingPlan
		lookupErr error
		wantErr   error
	}{
		{
			name:      "unknown Stripe price",
			lookupErr: ErrPlanNotFound,
			wantErr:   ErrPlanNotFound,
		},
		{
			name:    "missing plan",
			wantErr: ErrPlanNotFound,
		},
		{
			name: "invalid plan ID",
			plan: &BillingPlan{
				StripePriceID: "price_valid",
			},
			wantErr: ErrPlanNotFound,
		},
		{
			name: "incorrect price mapping",
			plan: &BillingPlan{
				ID:            2,
				StripePriceID: "price_different",
			},
			wantErr: ErrSubscriptionPriceMismatch,
		},
		{
			name: "missing mapped price",
			plan: &BillingPlan{
				ID: 2,
			},
			wantErr: ErrStripePriceMissing,
		},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			repo := &renewalPriceTestRepository{
				resolvedPlan: test.plan,
				lookupErr:    test.lookupErr,
			}

			service := NewService(
				repo, checkoutConfig(), nil, nil,
			)

			plan, err := service.resolveRenewalPlan(
				context.Background(),
				priceSecuritySubscription("price_valid", 1),
			)

			if !errors.Is(err, test.wantErr) {
				t.Fatalf("expected %v, got %v", test.wantErr, err)
			}

			if plan != nil {
				t.Fatal("invalid price returned a plan")
			}

			if repo.requestedPrice != "price_valid" {
				t.Fatal("incorrect Stripe price lookup")
			}
		})
	}
}

func TestRenewalPriceSecurityResolvesValidPlans(t *testing.T) {
	tests := []struct {
		name    string
		priceID string
		planID  uint
	}{
		{"solo monthly", "price_solo_monthly", 2},
		{"solo annual", "price_solo_annual", 3},
		{"duo monthly", "price_duo_monthly", 4},
		{"duo annual", "price_duo_annual", 5},
		{"company monthly", "price_company_monthly", 6},
		{"company annual", "price_company_annual", 7},
		{"recruiter monthly", "price_recruiter_monthly", 8},
		{"recruiter annual", "price_recruiter_annual", 9},
		{"household monthly", "price_household_monthly", 10},
		{"household annual", "price_household_annual", 11},
		{"small team monthly", "price_team_monthly", 12},
		{"small team annual", "price_team_annual", 13},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			repo := &renewalPriceTestRepository{
				resolvedPlan: &BillingPlan{
					ID:            test.planID,
					StripePriceID: test.priceID,
				},
			}

			service := NewService(
				repo, checkoutConfig(), nil, nil,
			)

			plan, err := service.resolveRenewalPlan(
				context.Background(),
				priceSecuritySubscription(test.priceID, 1),
			)

			if err != nil {
				t.Fatal(err)
			}

			if plan == nil || plan.ID != test.planID {
				t.Fatal("incorrect renewal plan resolved")
			}

			if repo.requestedPrice != test.priceID ||
				repo.lookupCount != 1 {
				t.Fatal("incorrect price lookup")
			}
		})
	}
}
