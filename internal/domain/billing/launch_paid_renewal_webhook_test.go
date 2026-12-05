package billing

import (
	"context"
	"testing"
	"time"

	"github.com/stripe/stripe-go/v86"
)

func TestLaunchPaidRenewalIntegration(t *testing.T) {
	cases := []struct {
		name   string
		mutate func(
			*launchPaidRenewalIdentity,
			*launchStripeInvoiceDetails,
		)
		allowed bool
	}{
		{"valid_paid_renewal", nil, true},

		{"wrong_request",
			func(i *launchPaidRenewalIdentity, d *launchStripeInvoiceDetails) {
				i.RequestID = "launch_other"
			}, false},

		{"missing_user",
			func(i *launchPaidRenewalIdentity, d *launchStripeInvoiceDetails) {
				i.UserID = 0
			}, false},

		{"missing_plan",
			func(i *launchPaidRenewalIdentity, d *launchStripeInvoiceDetails) {
				i.PlanID = 0
			}, false},

		{"wrong_invoice",
			func(i *launchPaidRenewalIdentity, d *launchStripeInvoiceDetails) {
				d.InvoiceID = "in_other"
			}, false},

		{"wrong_customer",
			func(i *launchPaidRenewalIdentity, d *launchStripeInvoiceDetails) {
				d.CustomerID = "sub_wrong"
			}, false},

		{"wrong_subscription",
			func(i *launchPaidRenewalIdentity, d *launchStripeInvoiceDetails) {
				d.SubscriptionID = "cus_wrong"
			}, false},

		{"missing_coupon",
			func(i *launchPaidRenewalIdentity, d *launchStripeInvoiceDetails) {
				d.CouponID = ""
			}, false},

		{"invalid_period",
			func(i *launchPaidRenewalIdentity, d *launchStripeInvoiceDetails) {
				d.PeriodEnd = d.PeriodStart
			}, false},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			now := time.Date(
				2027, 5, 15, 12, 0, 0, 0, time.UTC,
			)

			identity := launchPaidRenewalIdentity{
				RequestID: "launch-renewal-in_test",
				UserID:    1,
				PlanID:    2,
			}

			details := launchStripeInvoiceDetails{
				InvoiceID:           "in_test",
				CustomerID:          "cus_test",
				SubscriptionID:      "sub_test",
				PriceID:             "price_test",
				CouponID:            "coupon_test",
				PeriodStart:         now,
				PeriodEnd:           now.AddDate(0, 1, 0),
				CreatedAt:           now,
				PaidAt:              now.Add(time.Minute),
				BaseAmountPence:     899,
				DiscountAmountPence: 180,
				PayableAmountPence:  719,
			}

			if tc.mutate != nil {
				tc.mutate(&identity, &details)
			}

			request, err := buildLaunchPaidRenewalRequest(
				identity, details,
			)

			if (err == nil) != tc.allowed {
				t.Fatalf(
					"expected allowed=%v, got %v",
					tc.allowed, err,
				)
			}

			if tc.allowed {
				if request.Evidence.AmountPaidPence != 719 ||
					request.Evidence.DiscountPence != 180 ||
					request.Evidence.SubtotalPence != 899 ||
					request.Evidence.Currency != "gbp" ||
					!request.PeriodStart.Equal(details.PeriodStart) ||
					!request.PeriodEnd.Equal(details.PeriodEnd) ||
					!request.Evidence.PaidAt.Equal(details.PaidAt) {
					t.Fatal("incorrect payment evidence mapping")
				}
			}
		})
	}

	t.Run("ordinary_invoice_bypass", func(t *testing.T) {
		service := &Service{}

		invoice := &stripe.Invoice{
			BillingReason: "subscription_create",
		}

		handled, err := service.handleLaunchPaidRenewal(
			context.Background(), invoice,
		)

		if handled || err != nil {
			t.Fatalf(
				"ordinary invoice interrupted: %v %v",
				handled, err,
			)
		}
	})
}
