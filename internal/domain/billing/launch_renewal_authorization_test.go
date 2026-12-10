package billing

import (
	"encoding/json"
	"testing"
	"time"

	"github.com/stripe/stripe-go/v86"
)

func TestLaunchRenewalInvoiceUpdate(t *testing.T) {
	const fixture = `{
        "id":"in_renewal",
        "customer":"cus_launch",
        "status":"draft",
        "billing_reason":"subscription_cycle",
        "currency":"gbp",
        "created":1809129600,
        "subtotal":899,
        "total":899,
        "parent":{
            "type":"subscription_details",
            "subscription_details":{
                "subscription":"sub_launch"
            }
        },
        "lines":{
            "has_more":false,
            "data":[{
                "id":"il_renewal",
                "invoice":"in_renewal",
                "currency":"gbp",
                "quantity":1,
                "amount":899,
                "subtotal":899
            }]
        }
    }`

	type input struct {
		invoice       *stripe.Invoice
		authorization launchRenewalAuthorization
		couponID      string
		requestID     string
		now           time.Time
	}

	cases := []struct {
		name    string
		mutate  func(*input)
		allowed bool
	}{
		{"valid_renewal", nil, true},

		{"missing_invoice",
			func(i *input) {
				i.invoice = nil
			}, false},

		{"wrong_customer",
			func(i *input) {
				i.invoice.Customer.ID = "cus_other"
			}, false},

		{"wrong_subscription",
			func(i *input) {
				i.authorization.SubscriptionID = "sub_other"
			}, false},

		{"finalized_invoice",
			func(i *input) {
				i.invoice.Status = "open"
			}, false},

		{"paid_invoice",
			func(i *input) {
				i.invoice.Status = "paid"
			}, false},

		{"initial_checkout_invoice",
			func(i *input) {
				i.invoice.BillingReason = "subscription_create"
			}, false},

		{"wrong_currency",
			func(i *input) {
				i.invoice.Currency = "usd"
			}, false},

		{"discount_not_required",
			func(i *input) {
				i.authorization.Decision.DiscountRequired = false
			}, false},

		{"exact_discount_expiry",
			func(i *input) {
				i.now = *i.authorization.Decision.Authorization.DiscountEndsAt
			}, false},

		{"missing_expiry",
			func(i *input) {
				i.authorization.Decision.Authorization.DiscountEndsAt = nil
			}, false},

		{"incorrect_base_amount",
			func(i *input) {
				i.invoice.Subtotal++
			}, false},

		{"incorrect_discount",
			func(i *input) {
				i.authorization.Decision.Authorization.DiscountAmountPence++
			}, false},

		{"incorrect_payable_amount",
			func(i *input) {
				i.authorization.Decision.Authorization.PayableAmountPence++
			}, false},

		{"existing_discount",
			func(i *input) {
				i.invoice.Discounts = []*stripe.Discount{
					{ID: "di_existing"},
				}
			}, false},

		{"customer_credit",
			func(i *input) {
				i.invoice.StartingBalance = -100
			}, false},

		{"incomplete_lines",
			func(i *input) {
				i.invoice.Lines.HasMore = true
			}, false},

		{"wrong_quantity",
			func(i *input) {
				i.invoice.Lines.Data[0].Quantity = 2
			}, false},

		{"missing_coupon",
			func(i *input) {
				i.couponID = ""
			}, false},

		{"missing_request",
			func(i *input) {
				i.requestID = ""
			}, false},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			var invoice stripe.Invoice

			if err := json.Unmarshal(
				[]byte(fixture), &invoice,
			); err != nil {
				t.Fatal(err)
			}

			now := time.Unix(
				invoice.Created, 0,
			).UTC().Add(time.Minute)

			deadline := now.AddDate(0, 1, 0)

			i := input{
				invoice:   &invoice,
				couponID:  "coupon_launch",
				requestID: "launch_renewal_test",
				now:       now,
				authorization: launchRenewalAuthorization{
					UserID:         1,
					PlanID:         2,
					CustomerID:     "cus_launch",
					SubscriptionID: "sub_launch",
					PriceID:        "price_launch",
					Decision: launchRenewalDecision{
						DiscountRequired: true,
						Authorization: launchInvoiceAuthorization{
							BaseAmountPence:     899,
							DiscountAmountPence: 180,
							PayableAmountPence:  719,
							DiscountEndsAt:      &deadline,
						},
					},
				},
			}

			if tc.mutate != nil {
				tc.mutate(&i)
			}

			params, err := buildLaunchRenewalInvoiceUpdate(
				i.invoice,
				i.authorization,
				i.couponID,
				i.requestID,
				i.now,
			)

			if (err == nil) != tc.allowed {
				t.Fatalf(
					"expected allowed=%v, got %v",
					tc.allowed, err,
				)
			}

			if !tc.allowed {
				return
			}

			if params == nil ||
				params.AutoAdvance == nil ||
				*params.AutoAdvance ||
				len(params.Discounts) != 1 ||
				params.Discounts[0].Coupon == nil ||
				*params.Discounts[0].Coupon != i.couponID ||
				params.Metadata["launch_request_id"] != i.requestID ||
				params.IdempotencyKey == nil ||
				*params.IdempotencyKey !=
					"jobira-launch-renewal-"+i.requestID {
				t.Fatal("incorrect invoice update parameters")
			}
		})
	}
}
