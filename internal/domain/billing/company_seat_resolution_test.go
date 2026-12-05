package billing

import (
	"context"
	"testing"

	"github.com/stripe/stripe-go/v86"
)

func TestCommercialCompanySeatResolution(t *testing.T) {
	cases := []struct {
		name       string
		family     string
		tier       string
		interval   string
		amount     int
		currency   string
		active     bool
		prices     []string
		quantities []int64
		expected   int64
		valid      bool
	}{
		{
			"SingleItemLegacy",
			"solo", "legacy", "monthly", 0, "gbp", false,
			[]string{"price_base"},
			[]int64{1},
			0, true,
		},
		{
			"MonthlyStandard",
			"company", "standard", "monthly", 299, "gbp", true,
			[]string{"price_base", "price_seat"},
			[]int64{1, 3},
			3, true,
		},
		{
			"AnnualPremiumReverseOrder",
			"company", "premium", "annual", 2990, "gbp", true,
			[]string{"price_seat", "price_base"},
			[]int64{5, 1},
			5, true,
		},
		{
			"WrongAccountFamily",
			"duo", "standard", "monthly", 299, "gbp", true,
			[]string{"price_base", "price_seat"},
			[]int64{1, 2},
			0, false,
		},
		{
			"LegacyCompanyAddonDenied",
			"company", "legacy", "monthly", 299, "gbp", true,
			[]string{"price_base", "price_seat"},
			[]int64{1, 2},
			0, false,
		},
		{
			"WrongAnnualAmount",
			"company", "premium", "annual", 299, "gbp", true,
			[]string{"price_base", "price_seat"},
			[]int64{1, 2},
			0, false,
		},
		{
			"WrongCurrency",
			"company", "standard", "monthly", 299, "usd", true,
			[]string{"price_base", "price_seat"},
			[]int64{1, 2},
			0, false,
		},
		{
			"InactiveSeatPrice",
			"company", "standard", "monthly", 299, "gbp", false,
			[]string{"price_base", "price_seat"},
			[]int64{1, 2},
			0, false,
		},
		{
			"UnknownAdditionalPrice",
			"company", "standard", "monthly", 299, "gbp", true,
			[]string{"price_base", "price_unknown"},
			[]int64{1, 2},
			0, false,
		},
		{
			"DuplicateBasePrice",
			"company", "standard", "monthly", 299, "gbp", true,
			[]string{"price_base", "price_base"},
			[]int64{1, 1},
			0, false,
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			plan := &companySeatBillingPlan{
				PlanID:          10,
				Family:          tc.family,
				Tier:            tc.tier,
				Interval:        tc.interval,
				BasePriceID:     "price_base",
				SeatPriceID:     "price_seat",
				SeatAmountPence: tc.amount,
				SeatCurrency:    tc.currency,
				SeatPriceActive: tc.active,
			}

			lookup := func(
				ctx context.Context,
				priceID string,
			) (*companySeatBillingPlan, error) {
				if priceID == plan.BasePriceID {
					return plan, nil
				}

				return nil, ErrPlanNotFound
			}

			subscription := &stripe.Subscription{
				ID:    "sub_company_test",
				Items: &stripe.SubscriptionItemList{},
			}

			for i, price := range tc.prices {
				subscription.Items.Data = append(
					subscription.Items.Data,
					&stripe.SubscriptionItem{
						ID: "si_" + price,
						Price: &stripe.Price{
							ID: price,
						},
						Quantity: tc.quantities[i],
					},
				)
			}

			result, err := resolveCompanySeatSubscription(
				context.Background(),
				subscription,
				lookup,
			)

			if !tc.valid {
				if err == nil || result != nil {
					t.Fatalf(
						"invalid subscription accepted: %+v",
						result,
					)
				}

				return
			}

			if err != nil {
				t.Fatal(err)
			}

			if result == nil ||
				result.PlanID != 10 ||
				result.Quantity != tc.expected ||
				result.BasePriceID != "price_base" {
				t.Fatalf(
					"unexpected resolved subscription: %+v",
					result,
				)
			}

			if tc.expected > 0 {
				if result.SeatPriceID != "price_seat" ||
					result.SeatItemID != "si_price_seat" {
					t.Fatalf(
						"incorrect seat binding: %+v",
						result,
					)
				}
			}
		})
	}
}
