package billing

import (
	"testing"
	"time"

	"github.com/rodrigueghenda/jobira/internal/domain/referrals"
	"github.com/stripe/stripe-go/v86"
)

func TestCommercialReferralRenewalFinalizationDenials(t *testing.T) {
	now := time.Now().UTC().Truncate(time.Second)

	cases := []struct {
		name   string
		mutate func(
			*referrals.CommercialPaymentAuthorization,
			*stripe.Invoice,
			*stripe.Subscription,
		)
	}{
		{
			"01_expired_authorization",
			func(a *referrals.CommercialPaymentAuthorization, i *stripe.Invoice, s *stripe.Subscription) {
				a.ExpiresAt = now
			},
		},
		{
			"02_wrong_authorization_kind",
			func(a *referrals.CommercialPaymentAuthorization, i *stripe.Invoice, s *stripe.Subscription) {
				a.Kind = "checkout"
			},
		},
		{
			"03_unsubmitted_authorization",
			func(a *referrals.CommercialPaymentAuthorization, i *stripe.Invoice, s *stripe.Subscription) {
				a.Status = "coupon_created"
			},
		},
		{
			"04_already_advancing",
			func(a *referrals.CommercialPaymentAuthorization, i *stripe.Invoice, s *stripe.Subscription) {
				i.AutoAdvance = true
			},
		},
		{
			"05_wrong_invoice",
			func(a *referrals.CommercialPaymentAuthorization, i *stripe.Invoice, s *stripe.Subscription) {
				i.ID = "in_wrong"
			},
		},
		{
			"06_wrong_subscription",
			func(a *referrals.CommercialPaymentAuthorization, i *stripe.Invoice, s *stripe.Subscription) {
				s.ID = "sub_wrong"
			},
		},
		{
			"07_future_invoice",
			func(a *referrals.CommercialPaymentAuthorization, i *stripe.Invoice, s *stripe.Subscription) {
				i.Created = now.Add(time.Hour).Unix()
			},
		},
		{
			"08_wrong_coupon",
			func(a *referrals.CommercialPaymentAuthorization, i *stripe.Invoice, s *stripe.Subscription) {
				a.CouponID = "coupon_wrong"
			},
		},
		{
			"09_wrong_discount",
			func(a *referrals.CommercialPaymentAuthorization, i *stripe.Invoice, s *stripe.Subscription) {
				a.DiscountAmountPence = 1
			},
		},
		{
			"10_missing_invoice_evidence",
			func(a *referrals.CommercialPaymentAuthorization, i *stripe.Invoice, s *stripe.Subscription) {
				i.Metadata = nil
			},
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			a := &referrals.CommercialPaymentAuthorization{
				UserID:              10,
				PlanID:              20,
				RewardID:            30,
				RequestID:           "commercial_test_request",
				Kind:                "renewal",
				CustomerID:          "cus_test",
				PriceID:             "price_test",
				ProductID:           "prod_test",
				SubscriptionID:      "sub_test",
				InvoiceID:           "in_test",
				BaseAmountPence:     1000,
				DiscountAmountPence: 200,
				PayableAmountPence:  800,
				AuthorizedAt:        now.Add(-time.Minute),
				ExpiresAt:           now.Add(time.Hour),
				Status:              "submitted",
			}

			a.CouponID = commercialReferralCouponID(a.RequestID)

			invoice := &stripe.Invoice{
				ID:      a.InvoiceID,
				Created: now.Unix(),
				Metadata: map[string]string{
					"commercial_referral_request_id": a.RequestID,
				},
			}

			subscription := &stripe.Subscription{
				ID: a.SubscriptionID,
			}

			if err := validateCommercialReferralExecution(a, now); err != nil {
				t.Fatalf("invalid baseline authorization: %v", err)
			}

			tc.mutate(a, invoice, subscription)

			params, err := authorizeCommercialReferralRenewalFinalization(
				invoice, subscription, a, now,
			)

			if err == nil || params != nil {
				t.Fatalf("unsafe finalization accepted: %v %v", params, err)
			}
		})
	}
}
