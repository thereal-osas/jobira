package billing

import (
	"errors"
	"testing"
	"time"
)

func TestCompanySeatPurchaseBinding(t *testing.T) {
	type fixture struct {
		evidence companySeatPaymentEvidence
		expected companySeatPaymentExpectation
		previous int64
	}

	cases := []struct {
		name   string
		valid  bool
		mutate func(*fixture)
	}{
		{
			name:  "authorised_paid_purchase",
			valid: true,
		},
		{
			name:  "first_additional_seat_purchase",
			valid: true,
			mutate: func(f *fixture) {
				f.previous = 0
			},
		},
		{
			name: "missing_invoice",
			mutate: func(f *fixture) {
				f.evidence.InvoiceID = ""
			},
		},
		{
			name: "wrong_customer",
			mutate: func(f *fixture) {
				f.evidence.CustomerID = "cus_other"
			},
		},
		{
			name: "wrong_subscription",
			mutate: func(f *fixture) {
				f.evidence.SubscriptionID = "sub_other"
			},
		},
		{
			name: "missing_owner",
			mutate: func(f *fixture) {
				f.expected.UserID = 0
			},
		},
		{
			name: "quantity_reduction",
			mutate: func(f *fixture) {
				f.previous = 5
			},
		},
		{
			name: "unpaid_invoice",
			mutate: func(f *fixture) {
				f.evidence.Status = "open"
			},
		},
		{
			name: "outstanding_payment",
			mutate: func(f *fixture) {
				f.evidence.AmountRemaining = 299
			},
		},
		{
			name: "incorrect_currency",
			mutate: func(f *fixture) {
				f.evidence.Currency = "usd"
			},
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			now := time.Now().UTC()

			f := fixture{
				evidence: companySeatPaymentEvidence{
					InvoiceID:       "in_company",
					CustomerID:      "cus_company",
					SubscriptionID:  "sub_company",
					Status:          "paid",
					Currency:        "gbp",
					AmountRemaining: 0,
					PaidAt:          now,
				},
				expected: companySeatPaymentExpectation{
					UserID:         10,
					PlanID:         20,
					CustomerID:     "cus_company",
					SubscriptionID: "sub_company",
					PeriodEnd:      now.AddDate(0, 0, 15),
					Items: resolvedCompanySeatItems{
						PlanID:      20,
						Interval:    "monthly",
						BasePriceID: "price_base",
						SeatPriceID: "price_seat",
						SeatItemID:  "si_seat",
						Quantity:    3,
					},
				},
				previous: 2,
			}

			if tc.mutate != nil {
				tc.mutate(&f)
			}

			err := validateCompanySeatPurchaseBinding(
				f.evidence,
				f.expected,
				f.previous,
			)

			if tc.valid {
				if err != nil {
					t.Fatal(err)
				}

				return
			}

			if !errors.Is(
				err,
				ErrInvalidCompanySeatPayment,
			) {
				t.Fatalf(
					"expected invalid payment error, got %v",
					err,
				)
			}
		})
	}
}
