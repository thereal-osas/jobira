package billing

import (
	"errors"
	"testing"
	"time"
)

func TestCompanySeatPaymentEvidence(t *testing.T) {
	now := time.Date(
		2026, 12, 2, 12, 0, 0, 0, time.UTC,
	)

	start := now.Add(-24 * time.Hour)
	end := start.AddDate(0, 1, 0)

	type mutation func(
		*companySeatPaymentEvidence,
		*companySeatPaymentExpectation,
	)

	type scenario struct {
		name   string
		valid  bool
		change mutation
	}

	groups := []struct {
		name  string
		cases []scenario
	}{
		{
			"ValidPayments",
			[]scenario{
				{"Monthly", true, nil},
				{"Annual", true, func(e *companySeatPaymentEvidence, x *companySeatPaymentExpectation) {
					x.Items.Interval = "annual"
					x.PeriodEnd = start.AddDate(1, 0, 0)
					e.Lines[0].PeriodEnd = x.PeriodEnd
					e.Lines[0].Amount = 8970
				}},
				{"MultipleSeats", true, func(e *companySeatPaymentEvidence, x *companySeatPaymentExpectation) {
					x.Items.Quantity = 10
					e.Lines[0].Quantity = 10
					e.Lines[0].Amount = 2990
				}},
			},
		},
		{
			"PaymentStatus",
			[]scenario{
				{"OpenInvoice", false, func(e *companySeatPaymentEvidence, x *companySeatPaymentExpectation) {
					e.Status = "open"
				}},
				{"UnpaidBalance", false, func(e *companySeatPaymentEvidence, x *companySeatPaymentExpectation) {
					e.AmountRemaining = 299
				}},
				{"MissingPaymentTime", false, func(e *companySeatPaymentEvidence, x *companySeatPaymentExpectation) {
					e.PaidAt = time.Time{}
				}},
			},
		},
		{
			"Ownership",
			[]scenario{
				{"WrongCustomer", false, func(e *companySeatPaymentEvidence, x *companySeatPaymentExpectation) {
					e.CustomerID = "cus_other"
				}},
				{"WrongSubscription", false, func(e *companySeatPaymentEvidence, x *companySeatPaymentExpectation) {
					e.SubscriptionID = "sub_other"
				}},
				{"MissingUser", false, func(e *companySeatPaymentEvidence, x *companySeatPaymentExpectation) {
					x.UserID = 0
				}},
			},
		},
		{
			"CatalogueBinding",
			[]scenario{
				{"WrongPlan", false, func(e *companySeatPaymentEvidence, x *companySeatPaymentExpectation) {
					x.PlanID = 99
				}},
				{"WrongCurrency", false, func(e *companySeatPaymentEvidence, x *companySeatPaymentExpectation) {
					e.Currency = "usd"
				}},
				{"InvalidInterval", false, func(e *companySeatPaymentEvidence, x *companySeatPaymentExpectation) {
					x.Items.Interval = "weekly"
				}},
			},
		},
		{
			"SeatIdentity",
			[]scenario{
				{"WrongSeatPrice", false, func(e *companySeatPaymentEvidence, x *companySeatPaymentExpectation) {
					e.Lines[0].PriceID = "price_other"
				}},
				{"WrongSeatItem", false, func(e *companySeatPaymentEvidence, x *companySeatPaymentExpectation) {
					e.Lines[0].SubscriptionItemID = "si_other"
				}},
				{"BasePriceCollision", false, func(e *companySeatPaymentEvidence, x *companySeatPaymentExpectation) {
					x.Items.BasePriceID = x.Items.SeatPriceID
				}},
			},
		},
		{
			"SeatQuantity",
			[]scenario{
				{"InsufficientQuantity", false, func(e *companySeatPaymentEvidence, x *companySeatPaymentExpectation) {
					e.Lines[0].Quantity = 2
				}},
				{"ExcessQuantity", false, func(e *companySeatPaymentEvidence, x *companySeatPaymentExpectation) {
					e.Lines[0].Quantity = 4
				}},
				{"OverflowQuantity", false, func(e *companySeatPaymentEvidence, x *companySeatPaymentExpectation) {
					x.Items.Quantity = 2147483644
					e.Lines[0].Quantity = x.Items.Quantity
				}},
			},
		},
		{
			"BillingPeriod",
			[]scenario{
				{"ExpiredPeriod", false, func(e *companySeatPaymentEvidence, x *companySeatPaymentExpectation) {
					x.PeriodEnd = now
					e.Lines[0].PeriodEnd = now
				}},
				{"WrongPeriodStart", false, func(e *companySeatPaymentEvidence, x *companySeatPaymentExpectation) {
					e.Lines[0].PeriodStart = start.Add(-time.Hour)
				}},
				{"WrongPeriodEnd", false, func(e *companySeatPaymentEvidence, x *companySeatPaymentExpectation) {
					e.Lines[0].PeriodEnd = end.Add(time.Hour)
				}},
			},
		},
		{
			"StalePayment",
			[]scenario{
				{"PreviousPeriodPayment", false, func(e *companySeatPaymentEvidence, x *companySeatPaymentExpectation) {
					e.PaidAt = start.Add(-time.Second)
				}},
				{"FuturePayment", false, func(e *companySeatPaymentEvidence, x *companySeatPaymentExpectation) {
					e.PaidAt = now.Add(time.Hour)
				}},
				{"FutureBillingPeriod", false, func(e *companySeatPaymentEvidence, x *companySeatPaymentExpectation) {
					x.PeriodStart = now.Add(time.Hour)
					e.Lines[0].PeriodStart = x.PeriodStart
				}},
			},
		},
		{
			"InvoiceCompleteness",
			[]scenario{
				{"MissingInvoiceID", false, func(e *companySeatPaymentEvidence, x *companySeatPaymentExpectation) {
					e.InvoiceID = ""
				}},
				{"IncompleteLines", false, func(e *companySeatPaymentEvidence, x *companySeatPaymentExpectation) {
					e.LinesComplete = false
				}},
				{"MissingSeatLine", false, func(e *companySeatPaymentEvidence, x *companySeatPaymentExpectation) {
					e.Lines = nil
				}},
			},
		},
		{
			"AmbiguousEvidence",
			[]scenario{
				{"DuplicateSeatLine", false, func(e *companySeatPaymentEvidence, x *companySeatPaymentExpectation) {
					e.Lines = append(e.Lines, e.Lines[0])
				}},
				{"ZeroAmountLine", false, func(e *companySeatPaymentEvidence, x *companySeatPaymentExpectation) {
					e.Lines[0].Amount = 0
				}},
				{"UnreconciledProration", false, func(e *companySeatPaymentEvidence, x *companySeatPaymentExpectation) {
					e.Lines[0].Proration = true
				}},
			},
		},
	}

	for _, group := range groups {
		t.Run(group.name, func(t *testing.T) {
			for _, tc := range group.cases {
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
						InvoiceID:       "in_paid",
						CustomerID:      "cus_company",
						SubscriptionID:  "sub_company",
						Status:          "paid",
						Currency:        "gbp",
						AmountRemaining: 0,
						PaidAt:          start,
						LinesComplete:   true,
						Lines: []companySeatInvoiceLine{
							{
								SubscriptionItemID: "si_seat",
								PriceID:            "price_seat",
								Quantity:           3,
								Amount:             897,
								PeriodStart:        start,
								PeriodEnd:          end,
							},
						},
					}

					if tc.change != nil {
						tc.change(&evidence, &expected)
					}

					result, err := verifyCompanySeatPayment(
						evidence, expected, now,
					)

					if !tc.valid {
						if !errors.Is(
							err, ErrInvalidCompanySeatPayment,
						) || result != nil {
							t.Fatalf(
								"invalid payment accepted: %+v, %v",
								result, err,
							)
						}

						return
					}

					if err != nil {
						t.Fatal(err)
					}

					if result == nil ||
						result.UserID != expected.UserID ||
						result.PlanID != expected.PlanID ||
						result.SubscriptionID != expected.SubscriptionID ||
						result.SubscriptionItemID != expected.Items.SeatItemID ||
						result.PriceID != expected.Items.SeatPriceID ||
						result.InvoiceID != evidence.InvoiceID ||
						result.BillingInterval != expected.Items.Interval ||
						result.Quantity != expected.Items.Quantity ||
						!result.PaidPeriodEnd.Equal(expected.PeriodEnd) {
						t.Fatalf(
							"incorrect verified entitlement: %+v",
							result,
						)
					}
				})
			}
		})
	}
}
