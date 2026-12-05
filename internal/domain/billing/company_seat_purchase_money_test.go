package billing

import (
	"testing"
	"time"
)

func TestBoundCompanySeatMoney(t *testing.T) {
	cases := []struct {
		name           string
		interval       string
		unit           int
		previous       int64
		requested      int64
		debit          int64
		credit         int64
		wrongTimestamp bool
		invalid        bool
	}{
		{
			name:      "first_monthly_purchase",
			interval:  "monthly",
			unit:      299,
			requested: 2,
			debit:     299,
		},
		{
			name:      "monthly_quantity_increase",
			interval:  "monthly",
			unit:      299,
			previous:  2,
			requested: 4,
			debit:     598,
			credit:    299,
		},
		{
			name:      "annual_quantity_increase",
			interval:  "annual",
			unit:      2990,
			previous:  1,
			requested: 3,
			debit:     4485,
			credit:    1495,
		},
		{
			name:      "incorrect_monthly_unit_price",
			interval:  "monthly",
			unit:      1,
			requested: 2,
			debit:     2,
			invalid:   true,
		},
		{
			name:      "incorrect_annual_unit_price",
			interval:  "annual",
			unit:      299,
			requested: 2,
			debit:     299,
			invalid:   true,
		},
		{
			name:           "incorrect_proration_timestamp",
			interval:       "monthly",
			unit:           299,
			requested:      2,
			debit:          299,
			wrongTimestamp: true,
			invalid:        true,
		},
		{
			name:      "excessive_debit",
			interval:  "monthly",
			unit:      299,
			requested: 2,
			debit:     599,
			invalid:   true,
		},
		{
			name:      "excessive_credit",
			interval:  "monthly",
			unit:      299,
			previous:  1,
			requested: 3,
			debit:     600,
			credit:    300,
			invalid:   true,
		},
		{
			name:      "zero_net_charge",
			interval:  "monthly",
			unit:      299,
			previous:  1,
			requested: 2,
			debit:     299,
			credit:    299,
			invalid:   true,
		},
		{
			name:      "missing_previous_quantity_credit",
			interval:  "monthly",
			unit:      299,
			previous:  1,
			requested: 3,
			debit:     449,
			invalid:   true,
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			start := time.Date(
				2026, 12, 1, 0, 0, 0, 0, time.UTC,
			)

			end := start.AddDate(0, 1, 0)

			if tc.interval == "annual" {
				end = start.AddDate(1, 0, 0)
			}

			prorationAt := start.Add(
				end.Sub(start) / 2,
			)

			lineStart := prorationAt

			if tc.wrongTimestamp {
				lineStart = lineStart.Add(time.Second)
			}

			expected := companySeatPaymentExpectation{
				UserID:      10,
				PlanID:      20,
				PeriodStart: start,
				PeriodEnd:   end,
				Items: resolvedCompanySeatItems{
					PlanID:      20,
					Interval:    tc.interval,
					BasePriceID: "price_base",
					SeatPriceID: "price_seat",
					SeatItemID:  "si_seat",
					Quantity:    tc.requested,
				},
			}

			evidence := companySeatPaymentEvidence{
				PaidAt: prorationAt.Add(time.Minute),
				Lines: []companySeatInvoiceLine{
					{
						SubscriptionItemID: "si_seat",
						PriceID:            "price_seat",
						Quantity:           tc.requested,
						Amount:             tc.debit,
						PeriodStart:        lineStart,
						PeriodEnd:          end,
						Proration:          true,
					},
				},
			}

			if tc.credit > 0 {
				evidence.Lines = append(
					evidence.Lines,
					companySeatInvoiceLine{
						SubscriptionItemID: "si_seat",
						PriceID:            "price_seat",
						Quantity:           tc.previous,
						Amount:             -tc.credit,
						PeriodStart:        lineStart,
						PeriodEnd:          end,
						Proration:          true,
					},
				)
			}

			err := validateBoundCompanySeatMoney(
				evidence,
				expected,
				tc.previous,
				tc.unit,
				prorationAt,
			)

			if tc.invalid {
				if err == nil {
					t.Fatal("invalid monetary evidence accepted")
				}

				return
			}

			if err != nil {
				t.Fatalf(
					"valid monetary evidence rejected: %v",
					err,
				)
			}
		})
	}
}
