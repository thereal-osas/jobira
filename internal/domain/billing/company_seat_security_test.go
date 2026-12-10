package billing

import (
	"testing"

	"github.com/stripe/stripe-go/v86"
)

func TestCommercialCompanySeatPrices(t *testing.T) {
	cases := []struct {
		name     string
		interval string
		amount   int
		valid    bool
	}{
		{"Monthly", "monthly", 299, true},
		{"Annual", "annual", 2990, true},
		{"WeeklyDenied", "weekly", 0, false},
		{"EmptyDenied", "", 0, false},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			amount, valid := companySeatPricePence(tc.interval)

			if amount != tc.amount || valid != tc.valid {
				t.Fatalf(
					"amount=%d valid=%v",
					amount, valid,
				)
			}
		})
	}
}

func commercialSeatItem(
	price string,
	quantity int64,
) *stripe.SubscriptionItem {
	return &stripe.SubscriptionItem{
		ID:       "si_" + price,
		Price:    &stripe.Price{ID: price},
		Quantity: quantity,
	}
}

func TestCommercialCompanySeatItems(t *testing.T) {
	base := commercialSeatItem("price_base", 1)
	seats := commercialSeatItem("price_seats", 3)

	cases := []struct {
		name     string
		family   string
		interval string
		items    []*stripe.SubscriptionItem
		expected int64
		denied   bool
	}{
		{
			"BaseOnly", "company", "monthly",
			[]*stripe.SubscriptionItem{base}, 0, false,
		},
		{
			"MonthlyAdditionalSeats", "company", "monthly",
			[]*stripe.SubscriptionItem{base, seats}, 3, false,
		},
		{
			"AnnualAdditionalSeats", "company", "annual",
			[]*stripe.SubscriptionItem{base, seats}, 3, false,
		},
		{
			"ReversedItemOrder", "company", "monthly",
			[]*stripe.SubscriptionItem{seats, base}, 3, false,
		},
		{
			"MissingBaseDenied", "company", "monthly",
			[]*stripe.SubscriptionItem{seats}, 0, true,
		},
		{
			"DuplicateBaseDenied", "company", "monthly",
			[]*stripe.SubscriptionItem{base, base}, 0, true,
		},
		{
			"DuplicateSeatItemDenied", "company", "monthly",
			[]*stripe.SubscriptionItem{base, seats, seats}, 0, true,
		},
		{
			"UnknownPriceDenied", "company", "monthly",
			[]*stripe.SubscriptionItem{
				base, commercialSeatItem("price_unknown", 3),
			}, 0, true,
		},
		{
			"ZeroQuantityDenied", "company", "monthly",
			[]*stripe.SubscriptionItem{
				base, commercialSeatItem("price_seats", 0),
			}, 0, true,
		},
		{
			"NegativeQuantityDenied", "company", "monthly",
			[]*stripe.SubscriptionItem{
				base, commercialSeatItem("price_seats", -1),
			}, 0, true,
		},
		{
			"OverflowQuantityDenied", "company", "monthly",
			[]*stripe.SubscriptionItem{
				base, commercialSeatItem("price_seats", 2147483644),
			}, 0, true,
		},
		{
			"DuoSeatPurchaseDenied", "duo", "monthly",
			[]*stripe.SubscriptionItem{base, seats}, 0, true,
		},
		{
			"RecruiterSeatPurchaseDenied", "recruiter", "monthly",
			[]*stripe.SubscriptionItem{base, seats}, 0, true,
		},
		{
			"BaseQuantityEscalationDenied", "company", "monthly",
			[]*stripe.SubscriptionItem{
				commercialSeatItem("price_base", 2), seats,
			}, 0, true,
		},
		{
			"NilItemDenied", "company", "monthly",
			[]*stripe.SubscriptionItem{base, nil}, 0, true,
		},
		{
			"InvalidIntervalDenied", "company", "weekly",
			[]*stripe.SubscriptionItem{base, seats}, 0, true,
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			subscription := &stripe.Subscription{
				Items: &stripe.SubscriptionItemList{
					Data: tc.items,
				},
			}

			quantity, err := validateCompanySeatItems(
				subscription,
				tc.family,
				tc.interval,
				"price_base",
				"price_seats",
			)

			if tc.denied {
				if err == nil {
					t.Fatal("Expected rejection")
				}
				return
			}

			if err != nil || quantity != tc.expected {
				t.Fatalf(
					"quantity=%d expected=%d err=%v",
					quantity, tc.expected, err,
				)
			}
		})
	}
}
