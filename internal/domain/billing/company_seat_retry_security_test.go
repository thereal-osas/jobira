package billing

import (
	"testing"
	"time"
)

func TestCompanySeatRetryPreparationSecurity(t *testing.T) {
	original := companySeatPurchasePreparation{
		UserID:            10,
		PlanID:            20,
		CustomerID:        "cus_owner",
		SubscriptionID:    "sub_owner",
		SeatItemID:        "si_seat",
		SeatPriceID:       "price_seat",
		Interval:          "monthly",
		CurrentQuantity:   2,
		RequestedQuantity: 4,
		UnitAmountPence:   299,
		PeriodEnd: time.Date(
			2027, 1, 1, 0, 0, 0, 0, time.UTC,
		),
	}

	cases := []struct {
		name    string
		mutate  func(*companySeatPurchasePreparation)
		invalid bool
	}{
		{
			name: "unchanged_purchase",
		},
		{
			name: "changed_owner",
			mutate: func(p *companySeatPurchasePreparation) {
				p.UserID = 99
			},
			invalid: true,
		},
		{
			name: "changed_plan",
			mutate: func(p *companySeatPurchasePreparation) {
				p.PlanID = 99
			},
			invalid: true,
		},
		{
			name: "changed_customer",
			mutate: func(p *companySeatPurchasePreparation) {
				p.CustomerID = "cus_other"
			},
			invalid: true,
		},
		{
			name: "changed_subscription",
			mutate: func(p *companySeatPurchasePreparation) {
				p.SubscriptionID = "sub_other"
			},
			invalid: true,
		},
		{
			name: "changed_seat_item",
			mutate: func(p *companySeatPurchasePreparation) {
				p.SeatItemID = "si_other"
			},
			invalid: true,
		},
		{
			name: "changed_price",
			mutate: func(p *companySeatPurchasePreparation) {
				p.SeatPriceID = "price_other"
			},
			invalid: true,
		},
		{
			name: "changed_existing_quantity",
			mutate: func(p *companySeatPurchasePreparation) {
				p.CurrentQuantity = 3
			},
			invalid: true,
		},
		{
			name: "changed_billing_period",
			mutate: func(p *companySeatPurchasePreparation) {
				p.PeriodEnd = p.PeriodEnd.AddDate(0, 1, 0)
			},
			invalid: true,
		},
		{
			name: "changed_unit_amount",
			mutate: func(p *companySeatPurchasePreparation) {
				p.UnitAmountPence = 1
			},
			invalid: true,
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			current := original

			if tc.mutate != nil {
				tc.mutate(&current)
			}

			err := validateCompanySeatRetryPreparation(
				original,
				&current,
			)

			if tc.invalid {
				if err == nil {
					t.Fatal("stale purchase accepted")
				}

				return
			}

			if err != nil {
				t.Fatalf(
					"unchanged purchase rejected: %v",
					err,
				)
			}
		})
	}
}
