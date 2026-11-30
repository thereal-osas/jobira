package billing

import (
	"errors"
	"testing"

	"github.com/stripe/stripe-go/v86"
)

func priceSecuritySubscription(
	priceID string,
	quantity int64,
) *stripe.Subscription {
	return &stripe.Subscription{
		Items: &stripe.SubscriptionItemList{
			Data: []*stripe.SubscriptionItem{
				{
					Price: &stripe.Price{
						ID: priceID,
					},
					Quantity: quantity,
				},
			},
		},
	}
}

func TestSubscriptionPriceSecurityMissingData(t *testing.T) {
	tests := []struct {
		name          string
		subscription  *stripe.Subscription
		expectedPrice string
		expectedError error
	}{
		{
			name: "missing expected price",
			subscription: priceSecuritySubscription(
				"price_solo", 1,
			),
			expectedPrice: "",
			expectedError: ErrStripePriceMissing,
		},
		{
			name:          "missing subscription",
			subscription:  nil,
			expectedPrice: "price_solo",
			expectedError: ErrSubscriptionPriceMismatch,
		},
		{
			name:          "missing subscription items",
			subscription:  &stripe.Subscription{},
			expectedPrice: "price_solo",
			expectedError: ErrSubscriptionPriceMismatch,
		},
		{
			name:          "missing stripe price ID",
			subscription:  priceSecuritySubscription("", 1),
			expectedPrice: "price_solo",
			expectedError: ErrSubscriptionPriceMismatch,
		},
		{
			name: "missing price object",
			subscription: &stripe.Subscription{
				Items: &stripe.SubscriptionItemList{
					Data: []*stripe.SubscriptionItem{
						{Quantity: 1},
					},
				},
			},
			expectedPrice: "price_solo",
			expectedError: ErrSubscriptionPriceMismatch,
		},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			err := validateSubscriptionPrice(
				test.subscription,
				test.expectedPrice,
			)

			if !errors.Is(err, test.expectedError) {
				t.Fatalf(
					"expected %v, got %v",
					test.expectedError,
					err,
				)
			}
		})
	}
}

func TestSubscriptionPriceSecurityRejectsManipulation(t *testing.T) {
	multipleItems := priceSecuritySubscription(
		"price_company", 1,
	)

	multipleItems.Items.Data = append(
		multipleItems.Items.Data,
		&stripe.SubscriptionItem{
			Price: &stripe.Price{
				ID: "price_unexpected",
			},
			Quantity: 1,
		},
	)

	tests := []struct {
		name          string
		subscription  *stripe.Subscription
		expectedPrice string
	}{
		{
			name: "cheaper plan substitution",
			subscription: priceSecuritySubscription(
				"price_solo", 1,
			),
			expectedPrice: "price_company",
		},
		{
			name: "monthly instead of annual",
			subscription: priceSecuritySubscription(
				"price_monthly", 1,
			),
			expectedPrice: "price_annual",
		},
		{
			name: "unexpected quantity",
			subscription: priceSecuritySubscription(
				"price_company", 2,
			),
			expectedPrice: "price_company",
		},
		{
			name: "zero quantity",
			subscription: priceSecuritySubscription(
				"price_company", 0,
			),
			expectedPrice: "price_company",
		},
		{
			name:          "unexpected additional subscription item",
			subscription:  multipleItems,
			expectedPrice: "price_company",
		},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			err := validateSubscriptionPrice(
				test.subscription,
				test.expectedPrice,
			)

			if !errors.Is(
				err,
				ErrSubscriptionPriceMismatch,
			) {
				t.Fatalf(
					"expected price mismatch, got %v",
					err,
				)
			}
		})
	}
}

func TestSubscriptionPriceSecurityAcceptsCorrectPlan(t *testing.T) {
	prices := []string{
		"price_solo_monthly",
		"price_solo_annual",
		"price_duo_monthly",
		"price_small_team_monthly",
		"price_company_monthly",
		"price_company_annual",
		"price_recruiter_monthly",
		"price_household_monthly",
	}

	for _, priceID := range prices {
		t.Run(priceID, func(t *testing.T) {
			subscription := priceSecuritySubscription(
				priceID,
				1,
			)

			if err := validateSubscriptionPrice(
				subscription,
				priceID,
			); err != nil {
				t.Fatalf(
					"valid subscription rejected: %v",
					err,
				)
			}
		})
	}
}
