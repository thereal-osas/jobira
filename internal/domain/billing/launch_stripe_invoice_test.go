package billing

import (
	"encoding/json"
	"testing"

	"github.com/stripe/stripe-go/v86"
)

func TestLaunchStripeInvoiceAdapter(t *testing.T) {
	const invoiceJSON = `{
        "id":"in_launch",
        "customer":"cus_launch",
        "status":"paid",
        "currency":"gbp",
        "billing_reason":"subscription_create",
        "created":1809129600,
        "subtotal":899,
        "total":719,
        "amount_due":719,
        "amount_paid":719,
        "amount_remaining":0,
        "status_transitions":{
            "paid_at":1809129660
        },
        "parent":{
            "type":"subscription_details",
            "subscription_details":{
                "subscription":"sub_launch"
            }
        },
        "discounts":[{
            "id":"di_launch",
            "source":{
                "type":"coupon",
                "coupon":"coupon_launch"
            }
        }],
        "total_discount_amounts":[{
            "amount":180,
            "discount":"di_launch"
        }],
        "lines":{
            "has_more":false,
            "data":[{
                "id":"il_launch",
                "invoice":"in_launch",
                "currency":"gbp",
                "amount":899,
                "subtotal":899,
                "quantity":1,
                "period":{
                    "start":1809129600,
                    "end":1811808000
                },
                "pricing":{
                    "type":"price_details",
                    "price_details":{
                        "price":"price_launch"
                    }
                },
                "parent":{
                    "type":"subscription_item_details",
                    "subscription_item_details":{
                        "subscription":"sub_launch",
                        "subscription_item":"si_launch",
                        "proration":false
                    }
                },
                "discount_amounts":[{
                    "amount":180,
                    "discount":"di_launch"
                }]
            }]
        }
    }`

	const subscriptionJSON = `{
        "id":"sub_launch",
        "customer":"cus_launch",
        "status":"active",
        "items":{
            "has_more":false,
            "data":[{
                "id":"si_launch",
                "quantity":1,
                "price":{"id":"price_launch"},
                "current_period_start":1809129600,
                "current_period_end":1811808000
            }]
        }
    }`

	cases := []struct {
		name    string
		mutate  func(*stripe.Invoice, *stripe.Subscription)
		allowed bool
	}{
		{"valid_invoice", nil, true},

		{"wrong_customer",
			func(i *stripe.Invoice, s *stripe.Subscription) {
				s.Customer.ID = "cus_other"
			}, false},

		{"wrong_subscription",
			func(i *stripe.Invoice, s *stripe.Subscription) {
				s.ID = "sub_other"
			}, false},

		{"cancelled_subscription",
			func(i *stripe.Invoice, s *stripe.Subscription) {
				s.Status = "canceled"
			}, false},

		{"unpaid_invoice",
			func(i *stripe.Invoice, s *stripe.Subscription) {
				i.Status = "open"
			}, false},

		{"wrong_currency",
			func(i *stripe.Invoice, s *stripe.Subscription) {
				i.Currency = "usd"
			}, false},

		{"renewal_not_initial_checkout",
			func(i *stripe.Invoice, s *stripe.Subscription) {
				i.BillingReason = "subscription_cycle"
			}, false},

		{"outstanding_balance",
			func(i *stripe.Invoice, s *stripe.Subscription) {
				i.AmountRemaining = 1
			}, false},

		{"overpayment",
			func(i *stripe.Invoice, s *stripe.Subscription) {
				i.AmountOverpaid = 1
			}, false},

		{"off_stripe_payment",
			func(i *stripe.Invoice, s *stripe.Subscription) {
				i.AmountPaidOffStripe = 719
			}, false},

		{"customer_credit",
			func(i *stripe.Invoice, s *stripe.Subscription) {
				i.StartingBalance = -100
			}, false},

		{"incomplete_lines",
			func(i *stripe.Invoice, s *stripe.Subscription) {
				i.Lines.HasMore = true
			}, false},

		{"multiple_lines",
			func(i *stripe.Invoice, s *stripe.Subscription) {
				i.Lines.Data = append(
					i.Lines.Data, i.Lines.Data[0],
				)
			}, false},

		{"wrong_quantity",
			func(i *stripe.Invoice, s *stripe.Subscription) {
				i.Lines.Data[0].Quantity = 2
			}, false},

		{"wrong_period",
			func(i *stripe.Invoice, s *stripe.Subscription) {
				i.Lines.Data[0].Period.End++
			}, false},

		{"wrong_price",
			func(i *stripe.Invoice, s *stripe.Subscription) {
				s.Items.Data[0].Price.ID = "price_other"
			}, false},

		{"wrong_subscription_item",
			func(i *stripe.Invoice, s *stripe.Subscription) {
				s.Items.Data[0].ID = "si_other"
			}, false},

		{"missing_coupon",
			func(i *stripe.Invoice, s *stripe.Subscription) {
				i.Discounts[0].Source.Coupon = nil
			}, false},

		{"wrong_discount_amount",
			func(i *stripe.Invoice, s *stripe.Subscription) {
				i.TotalDiscountAmounts[0].Amount++
			}, false},

		{"incorrect_payment",
			func(i *stripe.Invoice, s *stripe.Subscription) {
				i.AmountPaid--
			}, false},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			var invoice stripe.Invoice
			var subscription stripe.Subscription

			if err := json.Unmarshal(
				[]byte(invoiceJSON), &invoice,
			); err != nil {
				t.Fatal(err)
			}

			if err := json.Unmarshal(
				[]byte(subscriptionJSON), &subscription,
			); err != nil {
				t.Fatal(err)
			}

			if tc.mutate != nil {
				tc.mutate(&invoice, &subscription)
			}

			details, err := extractLaunchStripeInvoice(
				&invoice, &subscription,
			)

			if (err == nil) != tc.allowed {
				t.Fatalf(
					"expected allowed=%v, got %v",
					tc.allowed, err,
				)
			}

			if tc.allowed {
				if details.CouponID != "coupon_launch" ||
					details.PriceID != "price_launch" ||
					details.BaseAmountPence != 899 ||
					details.DiscountAmountPence != 180 ||
					details.PayableAmountPence != 719 ||
					details.PeriodStart.Unix() != 1809129600 ||
					details.PeriodEnd.Unix() != 1811808000 {
					t.Fatalf("incorrect evidence: %+v", details)
				}
			}
		})
	}
}
