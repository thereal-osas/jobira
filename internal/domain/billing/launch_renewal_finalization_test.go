package billing

import (
	"encoding/json"
	"testing"
	"time"

	"github.com/stripe/stripe-go/v86"
)

func TestLaunchRenewalFinalization(t *testing.T) {
	const invoiceFixture = `{
        "id":"in_renewal",
        "customer":"cus_launch",
        "status":"draft",
        "billing_reason":"subscription_cycle",
        "currency":"gbp",
        "created":1809129600,
        "auto_advance":false,
        "subtotal":899,
        "total":719,
        "amount_due":719,
        "amount_paid":0,
        "metadata":{
            "launch_request_id":"launch-renewal-in_renewal"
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
                "coupon":{"id":"coupon_launch"}
            }
        }],
        "total_discount_amounts":[{
            "amount":180,
            "discount":"di_launch"
        }],
        "lines":{
            "has_more":false,
            "data":[{
                "id":"il_renewal",
                "invoice":"in_renewal",
                "quantity":1,
                "currency":"gbp",
                "amount":899,
                "subtotal":899,
                "parent":{
                    "type":"subscription_item_details",
                    "subscription_item_details":{
                        "subscription":"sub_launch",
                        "subscription_item":"si_launch",
                        "proration":false
                    }
                },
                "pricing":{
                    "type":"price_details",
                    "price_details":{
                        "price":"price_launch"
                    }
                },
                "period":{
                    "start":1809129600,
                    "end":1811808000
                }
            }]
        }
    }`

	const subscriptionFixture = `{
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

	type input struct {
		invoice       *stripe.Invoice
		subscription  *stripe.Subscription
		reservation   *launchRenewalReservation
		authorization launchRenewalAuthorization
		now           time.Time
	}

	cases := []struct {
		name    string
		mutate  func(*input)
		allowed bool
	}{
		{"valid_finalization", nil, true},

		{"missing_invoice",
			func(i *input) {
				i.invoice = nil
			}, false},

		{"missing_reservation",
			func(i *input) {
				i.reservation = nil
			}, false},

		{"reservation_not_submitted",
			func(i *input) {
				i.reservation.Status = "coupon_created"
			}, false},

		{"wrong_invoice",
			func(i *input) {
				i.reservation.InvoiceID = "in_other"
			}, false},

		{"wrong_customer",
			func(i *input) {
				i.reservation.CustomerID = "cus_other"
			}, false},

		{"wrong_subscription",
			func(i *input) {
				i.reservation.SubscriptionID = "sub_other"
			}, false},

		{"wrong_user",
			func(i *input) {
				i.reservation.UserID++
			}, false},

		{"wrong_plan",
			func(i *input) {
				i.reservation.PlanID++
			}, false},

		{"wrong_price",
			func(i *input) {
				i.reservation.PriceID = "price_other"
			}, false},

		{"wrong_coupon",
			func(i *input) {
				i.reservation.CouponID = "coupon_other"
			}, false},

		{"wrong_request",
			func(i *input) {
				i.reservation.RequestID = "launch_other"
			}, false},

		{"incorrect_ledger_amount",
			func(i *input) {
				i.reservation.PayableAmountPence++
			}, false},

		{"incorrect_invoice_amount",
			func(i *input) {
				i.invoice.Total++
			}, false},

		{"automatic_collection_already_enabled",
			func(i *input) {
				i.invoice.AutoAdvance = true
			}, false},

		{"expired_promotion",
			func(i *input) {
				i.now = i.reservation.DiscountEndsAt
			}, false},

		{"incorrect_expiry",
			func(i *input) {
				i.reservation.DiscountEndsAt =
					i.reservation.DiscountEndsAt.Add(time.Hour)
			}, false},

		{"wrong_period_start",
			func(i *input) {
				i.subscription.Items.Data[0].CurrentPeriodStart++
			}, false},

		{"wrong_period_end",
			func(i *input) {
				i.subscription.Items.Data[0].CurrentPeriodEnd++
			}, false},

		{"missing_line_period",
			func(i *input) {
				i.invoice.Lines.Data[0].Period = nil
			}, false},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			var invoice stripe.Invoice
			var subscription stripe.Subscription

			if err := json.Unmarshal(
				[]byte(invoiceFixture), &invoice,
			); err != nil {
				t.Fatal(err)
			}

			if err := json.Unmarshal(
				[]byte(subscriptionFixture), &subscription,
			); err != nil {
				t.Fatal(err)
			}

			created := time.Unix(invoice.Created, 0).UTC()
			now := created.Add(2 * time.Minute)
			deadline := created.AddDate(0, 1, 0)

			i := input{
				invoice:      &invoice,
				subscription: &subscription,
				now:          now,

				reservation: &launchRenewalReservation{
					launchPaymentReservation: launchPaymentReservation{
						RequestID:           "launch-renewal-in_renewal",
						UserID:              1,
						PlanID:              2,
						CustomerID:          "cus_launch",
						PriceID:             "price_launch",
						ProductID:           "prod_launch",
						BaseAmountPence:     899,
						DiscountAmountPence: 180,
						PayableAmountPence:  719,
						AuthorizedAt:        created.Add(time.Minute),
						DiscountStartsAt:    created.Add(-time.Hour),
						DiscountEndsAt:      deadline,
					},
					InvoiceID:      "in_renewal",
					SubscriptionID: "sub_launch",
					CouponID:       "coupon_launch",
					Status:         "submitted",
				},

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

			params, err := authorizeLaunchRenewalFinalization(
				i.invoice,
				i.subscription,
				i.reservation,
				i.authorization,
				i.now,
			)

			if (err == nil) != tc.allowed {
				t.Fatalf(
					"expected allowed=%v, got %v",
					tc.allowed, err,
				)
			}

			if tc.allowed {
				if params == nil ||
					params.AutoAdvance == nil ||
					!*params.AutoAdvance ||
					params.IdempotencyKey == nil ||
					*params.IdempotencyKey !=
						"jobira-renewal-release-launch-renewal-in_renewal" {
					t.Fatal("incorrect collection release parameters")
				}
			} else if params != nil {
				t.Fatal("unauthorized release parameters returned")
			}
		})
	}
}
