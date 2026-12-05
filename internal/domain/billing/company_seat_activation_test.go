package billing

import (
	"encoding/json"
	"testing"
	"time"

	"github.com/stripe/stripe-go/v86"
)

func TestCompanySeatInvoiceActivationEvidence(t *testing.T) {
	now := time.Now().UTC().Truncate(time.Second)
	start := now.Add(-time.Hour)
	end := start.Add(30 * 24 * time.Hour)

	cases := []struct {
		name      string
		mutate    func(map[string]interface{}, map[string]interface{})
		wantError bool
	}{
		{
			name: "valid_paid_invoice",
		},
		{
			name: "expanded_price",
			mutate: func(inv, line map[string]interface{}) {
				line["pricing"] = map[string]interface{}{
					"type": "price_details",
					"price_details": map[string]interface{}{
						"price": map[string]interface{}{
							"id": "price_seat",
						},
					},
				}
			},
		},
		{
			name: "missing_customer",
			mutate: func(inv, line map[string]interface{}) {
				delete(inv, "customer")
			},
			wantError: true,
		},
		{
			name: "missing_subscription",
			mutate: func(inv, line map[string]interface{}) {
				delete(inv, "parent")
			},
			wantError: true,
		},
		{
			name: "incomplete_invoice_lines",
			mutate: func(inv, line map[string]interface{}) {
				inv["lines"].(map[string]interface{})["has_more"] = true
			},
			wantError: true,
		},
		{
			name: "missing_paid_timestamp",
			mutate: func(inv, line map[string]interface{}) {
				delete(inv, "status_transitions")
			},
			wantError: true,
		},
		{
			name: "wrong_subscription_line",
			mutate: func(inv, line map[string]interface{}) {
				line["parent"] = map[string]interface{}{
					"type": "subscription_item_details",
					"subscription_item_details": map[string]interface{}{
						"subscription":      "sub_other",
						"subscription_item": "si_seat",
					},
				}
			},
			wantError: true,
		},
		{
			name: "unpaid_invoice",
			mutate: func(inv, line map[string]interface{}) {
				inv["status"] = "open"
			},
			wantError: true,
		},
		{
			name: "wrong_quantity",
			mutate: func(inv, line map[string]interface{}) {
				line["quantity"] = 1
			},
			wantError: true,
		},
		{
			name: "proration_rejected",
			mutate: func(inv, line map[string]interface{}) {
				parent := line["parent"].(map[string]interface{})
				details := parent["subscription_item_details"].(map[string]interface{})
				details["proration"] = true
			},
			wantError: true,
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			line := map[string]interface{}{
				"id":       "il_seat",
				"quantity": 2,
				"amount":   598,
				"period": map[string]interface{}{
					"start": start.Unix(),
					"end":   end.Unix(),
				},
				"parent": map[string]interface{}{
					"type": "subscription_item_details",
					"subscription_item_details": map[string]interface{}{
						"subscription":      "sub_company",
						"subscription_item": "si_seat",
						"proration":         false,
					},
				},
				"pricing": map[string]interface{}{
					"type": "price_details",
					"price_details": map[string]interface{}{
						"price": "price_seat",
					},
				},
			}

			inv := map[string]interface{}{
				"id":               "in_paid_seats",
				"object":           "invoice",
				"customer":         "cus_company",
				"status":           "paid",
				"currency":         "gbp",
				"amount_remaining": 0,
				"status_transitions": map[string]interface{}{
					"paid_at": now.Unix(),
				},
				"parent": map[string]interface{}{
					"type": "subscription_details",
					"subscription_details": map[string]interface{}{
						"subscription": "sub_company",
					},
				},
				"lines": map[string]interface{}{
					"object":   "list",
					"has_more": false,
					"data":     []interface{}{line},
				},
			}

			if tc.mutate != nil {
				tc.mutate(inv, line)
			}

			raw, err := json.Marshal(inv)
			if err != nil {
				t.Fatal(err)
			}

			var invoice stripe.Invoice

			if err := json.Unmarshal(raw, &invoice); err != nil {
				t.Fatal(err)
			}

			evidence, err := companySeatEvidenceFromInvoice(
				&invoice,
			)

			if err == nil {
				var payment *verifiedCompanySeatPayment

				payment, err = verifyCompanySeatPayment(
					evidence,
					companySeatPaymentExpectation{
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
							Quantity:    2,
						},
					},
					now,
				)

				if err == nil {
					if payment == nil ||
						payment.UserID != 10 ||
						payment.PlanID != 20 ||
						payment.Quantity != 2 ||
						payment.InvoiceID != "in_paid_seats" ||
						!payment.PaidPeriodEnd.Equal(end) {
						t.Fatal("incorrect verified payment")
					}
				}
			}

			if tc.wantError && err == nil {
				t.Fatal("expected payment rejection")
			}

			if !tc.wantError && err != nil {
				t.Fatalf("unexpected error: %v", err)
			}
		})
	}
}
