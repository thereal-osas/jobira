package billing

import (
	"encoding/json"
	"strings"
	"testing"
	"time"

	"github.com/rodrigueghenda/jobira/internal/domain/referrals"
	"github.com/stripe/stripe-go/v86"
)

func TestCommercialReferralRenewalFinalizationFunctional(t *testing.T) {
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
		authorization *referrals.CommercialPaymentAuthorization
		invoice       *stripe.Invoice
		subscription  *stripe.Subscription
		now           time.Time
	}

	valid := func(t *testing.T) input {
		t.Helper()

		requestID := "commercial-renewal-in_renewal"
		couponID := commercialReferralCouponID(requestID)

		raw := strings.ReplaceAll(
			invoiceFixture,
			"launch_request_id",
			"commercial_referral_request_id",
		)

		raw = strings.ReplaceAll(
			raw,
			"launch-renewal-in_renewal",
			requestID,
		)

		raw = strings.ReplaceAll(
			raw,
			"coupon_launch",
			couponID,
		)

		invoice := new(stripe.Invoice)
		subscription := new(stripe.Subscription)

		if err := json.Unmarshal([]byte(raw), invoice); err != nil {
			t.Fatal(err)
		}

		if err := json.Unmarshal(
			[]byte(subscriptionFixture),
			subscription,
		); err != nil {
			t.Fatal(err)
		}

		created := time.Unix(invoice.Created, 0).UTC()

		authorization := &referrals.CommercialPaymentAuthorization{
			RequestID:           requestID,
			RewardID:            100,
			UserID:              1,
			PlanID:              2,
			Kind:                "renewal",
			CustomerID:          "cus_launch",
			PriceID:             "price_launch",
			ProductID:           "prod_launch",
			SubscriptionID:      "sub_launch",
			InvoiceID:           "in_renewal",
			CouponID:            couponID,
			BaseAmountPence:     899,
			DiscountAmountPence: 180,
			PayableAmountPence:  719,
			AuthorizedAt:        created.Add(time.Minute),
			ExpiresAt:           created.Add(2 * time.Hour),
			Status:              "submitted",
		}

		return input{
			authorization: authorization,
			invoice:       invoice,
			subscription:  subscription,
			now:           created.Add(2 * time.Minute),
		}
	}

	cases := []struct {
		name    string
		mutate  func(*input)
		allowed bool
	}{
		{
			"01_valid_discounted_renewal",
			nil,
			true,
		},
		{
			"02_wrong_customer",
			func(i *input) {
				i.invoice.Customer.ID = "cus_other"
			},
			false,
		},
		{
			"03_wrong_subscription",
			func(i *input) {
				i.subscription.ID = "sub_other"
			},
			false,
		},
		{
			"04_wrong_invoice_amount",
			func(i *input) {
				i.invoice.Total++
			},
			false,
		},
		{
			"05_wrong_request_metadata",
			func(i *input) {
				i.invoice.Metadata["commercial_referral_request_id"] = "other"
			},
			false,
		},
		{
			"06_expired_authorization",
			func(i *input) {
				i.now = i.authorization.ExpiresAt
			},
			false,
		},
		{
			"07_wrong_billing_period_start",
			func(i *input) {
				i.subscription.Items.Data[0].CurrentPeriodStart++
			},
			false,
		},
		{
			"08_wrong_billing_period_end",
			func(i *input) {
				i.subscription.Items.Data[0].CurrentPeriodEnd++
			},
			false,
		},
		{
			"09_unsubmitted_authorization",
			func(i *input) {
				i.authorization.Status = "coupon_created"
			},
			false,
		},
		{
			"10_collection_already_enabled",
			func(i *input) {
				i.invoice.AutoAdvance = true
			},
			false,
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			i := valid(t)

			baseline, err := authorizeCommercialReferralRenewalFinalization(
				i.invoice,
				i.subscription,
				i.authorization,
				i.now,
			)

			if err != nil || baseline == nil {
				t.Fatalf("valid baseline rejected: %v", err)
			}

			if tc.mutate != nil {
				tc.mutate(&i)
			}

			params, err := authorizeCommercialReferralRenewalFinalization(
				i.invoice,
				i.subscription,
				i.authorization,
				i.now,
			)

			if tc.allowed {
				if err != nil ||
					params == nil ||
					params.AutoAdvance == nil ||
					!*params.AutoAdvance ||
					params.IdempotencyKey == nil ||
					*params.IdempotencyKey !=
						"jobira-referral-release-"+i.authorization.RequestID {
					t.Fatalf("incorrect finalization result: %v", err)
				}
			} else {
				if err == nil || params != nil {
					t.Fatal("invalid renewal finalization accepted")
				}
			}
		})
	}
}
