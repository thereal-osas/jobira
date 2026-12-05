package billing

import (
	"errors"
	"testing"
	"time"
)

func TestCompanySeatProrationPurchase(t *testing.T) {
	now := time.Date(
		2026, 12, 2, 12, 0, 0, 0, time.UTC,
	)

	start := now.AddDate(0, 0, -15)
	end := start.AddDate(0, 1, 0)

	type scenario struct {
		name     string
		previous int64
		valid    bool
		mutate   func(
			*companySeatPaymentEvidence,
			*companySeatPaymentExpectation,
		)
	}

	cases := []scenario{
		{
			name:     "first_monthly_purchase",
			previous: 0,
			valid:    true,
		},
		{
			name:     "increase_existing_seats",
			previous: 2,
			valid:    true,
		},
		{
			name:     "annual_purchase",
			previous: 0,
			valid:    true,
			mutate: func(e *companySeatPaymentEvidence, x *companySeatPaymentExpectation) {
				x.Items.Interval = "annual"
				x.PeriodEnd = start.AddDate(1, 0, 0)
				e.Lines[0].PeriodEnd = x.PeriodEnd
				e.Lines[0].Amount = 8500
			},
		},
		{
			name:     "unpaid_invoice",
			previous: 0,
			mutate: func(e *companySeatPaymentEvidence, x *companySeatPaymentExpectation) {
				e.Status = "open"
				e.AmountRemaining = 449
			},
		},
		{
			name:     "missing_previous_quantity_credit",
			previous: 2,
			mutate: func(e *companySeatPaymentEvidence, x *companySeatPaymentExpectation) {
				e.Lines = e.Lines[:1]
			},
		},
		{
			name:     "incorrect_previous_quantity",
			previous: 2,
			mutate: func(e *companySeatPaymentEvidence, x *companySeatPaymentExpectation) {
				e.Lines[1].Quantity = 1
			},
		},
		{
			name:     "incorrect_new_quantity",
			previous: 0,
			mutate: func(e *companySeatPaymentEvidence, x *companySeatPaymentExpectation) {
				e.Lines[0].Quantity = 4
			},
		},
		{
			name:     "credit_exceeds_debit",
			previous: 2,
			mutate: func(e *companySeatPaymentEvidence, x *companySeatPaymentExpectation) {
				e.Lines[1].Amount = -500
			},
		},
		{
			name:     "incorrect_seat_price",
			previous: 0,
			mutate: func(e *companySeatPaymentEvidence, x *companySeatPaymentExpectation) {
				e.Lines[0].PriceID = "price_other"
			},
		},
		{
			name:     "incorrect_proration_period",
			previous: 2,
			mutate: func(e *companySeatPaymentEvidence, x *companySeatPaymentExpectation) {
				e.Lines[1].PeriodStart = now.Add(-time.Hour)
			},
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			expected := companySeatPaymentExpectation{
				UserID:         10,
				PlanID:         20,
				CustomerID:     "cus_company",
				SubscriptionID: "sub_company",
				PeriodStart:    start,
				PeriodEnd:      end,
				Items: resolvedCompanySeatItems{
					PlanID:      20,
					Interval:    "monthly",
					BasePriceID: "price_base",
					SeatPriceID: "price_seat",
					SeatItemID:  "si_seat",
					Quantity:    3,
				},
			}

			evidence := companySeatPaymentEvidence{
				InvoiceID:       "in_prorated",
				CustomerID:      "cus_company",
				SubscriptionID:  "sub_company",
				Status:          "paid",
				Currency:        "gbp",
				AmountRemaining: 0,
				PaidAt:          now,
				LinesComplete:   true,
				Lines: []companySeatInvoiceLine{
					{
						SubscriptionItemID: "si_seat",
						PriceID:            "price_seat",
						Quantity:           3,
						Amount:             449,
						PeriodStart:        now,
						PeriodEnd:          end,
						Proration:          true,
					},
				},
			}

			if tc.previous > 0 {
				evidence.Lines = append(
					evidence.Lines,
					companySeatInvoiceLine{
						SubscriptionItemID: "si_seat",
						PriceID:            "price_seat",
						Quantity:           tc.previous,
						Amount:             -299,
						PeriodStart:        now,
						PeriodEnd:          end,
						Proration:          true,
					},
				)
			}

			if tc.mutate != nil {
				tc.mutate(&evidence, &expected)
			}

			result, err := verifyCompanySeatProration(
				evidence,
				expected,
				tc.previous,
				now,
			)

			if !tc.valid {
				if !errors.Is(
					err, ErrInvalidCompanySeatPayment,
				) || result != nil {
					t.Fatalf(
						"invalid proration accepted: %+v %v",
						result, err,
					)
				}

				return
			}

			if err != nil {
				t.Fatal(err)
			}

			if result == nil ||
				result.Quantity != expected.Items.Quantity ||
				result.UserID != expected.UserID ||
				result.PlanID != expected.PlanID ||
				result.SubscriptionID != expected.SubscriptionID ||
				result.InvoiceID != evidence.InvoiceID ||
				result.BillingInterval != expected.Items.Interval ||
				!result.PaidPeriodEnd.Equal(expected.PeriodEnd) {
				t.Fatalf(
					"incorrect paid entitlement: %+v",
					result,
				)
			}
		})
	}
}
