package billing

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/stripe/stripe-go/v86"
)

func TestCompanySeatPurchaseSubmission(t *testing.T) {
	cases := []struct {
		name      string
		mutate    func(*companySeatPurchaseRecord)
		response  string
		valid     bool
		wantCalls int
	}{
		{
			name:      "first_monthly_purchase",
			valid:     true,
			wantCalls: 1,
		},
		{
			name:      "existing_seat_increase",
			valid:     true,
			wantCalls: 1,
			mutate: func(r *companySeatPurchaseRecord) {
				r.Preparation.CurrentQuantity = 2
				r.Preparation.SeatItemID = "si_seat"
			},
		},
		{
			name:      "annual_purchase",
			valid:     true,
			wantCalls: 1,
			mutate: func(r *companySeatPurchaseRecord) {
				r.Preparation.Interval = "annual"
				r.Preparation.UnitAmountPence = 2990
			},
		},
		{
			name: "invalid_request_id",
			mutate: func(r *companySeatPurchaseRecord) {
				r.RequestID = "invalid"
			},
		},
		{
			name: "invalid_price_amount",
			mutate: func(r *companySeatPurchaseRecord) {
				r.Preparation.UnitAmountPence = 1
			},
		},
		{
			name: "quantity_reduction",
			mutate: func(r *companySeatPurchaseRecord) {
				r.Preparation.CurrentQuantity = 5
				r.Preparation.SeatItemID = "si_seat"
			},
		},
		{
			name: "missing_existing_item",
			mutate: func(r *companySeatPurchaseRecord) {
				r.Preparation.CurrentQuantity = 2
			},
		},
		{
			name:      "stripe_payment_error",
			response:  "error",
			wantCalls: 1,
		},
		{
			name:      "wrong_returned_customer",
			response:  "wrong_customer",
			wantCalls: 1,
		},
		{
			name:      "missing_invoice",
			response:  "missing_invoice",
			wantCalls: 1,
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			now := time.Now().UTC().Truncate(time.Second)

			record := &companySeatPurchaseRecord{
				RequestID:   "purchase_request_123456",
				ProrationAt: now,
				Preparation: companySeatPurchasePreparation{
					UserID:            10,
					PlanID:            20,
					CustomerID:        "cus_company",
					SubscriptionID:    "sub_company",
					SeatPriceID:       "price_seat",
					Interval:          "monthly",
					CurrentQuantity:   0,
					RequestedQuantity: 3,
					UnitAmountPence:   299,
					PeriodEnd:         now.AddDate(0, 0, 15),
				},
			}

			if tc.mutate != nil {
				tc.mutate(record)
			}

			calls := 0

			updater := func(
				id string,
				params *stripe.SubscriptionParams,
			) (*stripe.Subscription, error) {
				calls++

				if id != record.Preparation.SubscriptionID {
					t.Fatal("wrong subscription submitted")
				}

				if params.PaymentBehavior == nil ||
					*params.PaymentBehavior != "pending_if_incomplete" {
					t.Fatal("pending payment protection missing")
				}

				if params.ProrationBehavior == nil ||
					*params.ProrationBehavior != "always_invoice" {
					t.Fatal("immediate invoice missing")
				}

				if params.ProrationDate == nil ||
					*params.ProrationDate != record.ProrationAt.Unix() {
					t.Fatal("proration timestamp mismatch")
				}

				if params.IdempotencyKey == nil ||
					*params.IdempotencyKey !=
						"jobira-company-seat-"+record.RequestID {
					t.Fatal("incorrect idempotency key")
				}

				if len(params.Items) != 1 {
					t.Fatal("unexpected subscription item changes")
				}

				item := params.Items[0]

				if item.Quantity == nil ||
					*item.Quantity != record.Preparation.RequestedQuantity {
					t.Fatal("incorrect requested quantity")
				}

				if record.Preparation.CurrentQuantity == 0 {
					if item.ID != nil ||
						item.Price == nil ||
						*item.Price != record.Preparation.SeatPriceID {
						t.Fatal("incorrect new seat item")
					}
				} else {
					if item.ID == nil ||
						*item.ID != record.Preparation.SeatItemID ||
						item.Price != nil {
						t.Fatal("incorrect existing seat update")
					}
				}

				if tc.response == "error" {
					return nil, errors.New("stripe payment error")
				}

				result := &stripe.Subscription{
					ID: id,
					Customer: &stripe.Customer{
						ID: record.Preparation.CustomerID,
					},
					LatestInvoice: &stripe.Invoice{
						ID: "in_company_seats",
					},
				}

				switch tc.response {
				case "wrong_customer":
					result.Customer.ID = "cus_other"
				case "missing_invoice":
					result.LatestInvoice = nil
				}

				return result, nil
			}

			result, err := submitCompanySeatPurchase(
				context.Background(),
				record,
				updater,
			)

			if calls != tc.wantCalls {
				t.Fatalf(
					"Stripe calls: got %d want %d",
					calls, tc.wantCalls,
				)
			}

			if tc.valid {
				if err != nil || result == nil {
					t.Fatalf(
						"valid submission rejected: %v",
						err,
					)
				}

				return
			}

			if err == nil || result != nil {
				t.Fatal("invalid submission accepted")
			}
		})
	}
}
