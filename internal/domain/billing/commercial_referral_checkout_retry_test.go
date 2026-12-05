package billing

import (
	"testing"
	"time"

	"github.com/rodrigueghenda/jobira/internal/domain/referrals"
)

func TestCommercialCheckoutRetryBinding(t *testing.T) {
	now := time.Now().UTC()

	fixture := func() *referrals.CommercialPaymentAuthorization {
		return &referrals.CommercialPaymentAuthorization{
			RequestID:           "ref-checkout-retry",
			RewardID:            10,
			UserID:              1,
			PlanID:              2,
			Kind:                "checkout",
			CustomerID:          "cus_retry",
			PriceID:             "price_retry",
			ProductID:           "prod_retry",
			BaseAmountPence:     899,
			DiscountAmountPence: 180,
			PayableAmountPence:  719,
			AuthorizedAt:        now.Add(-time.Minute),
			ExpiresAt:           now.Add(time.Hour),
			Status:              "reserved",
		}
	}

	cases := []struct {
		name    string
		mutate  func(*referrals.CommercialPaymentAuthorization)
		wantErr bool
	}{
		{
			"01_valid_reserved",
			func(a *referrals.CommercialPaymentAuthorization) {},
			false,
		},
		{
			"02_valid_coupon_created",
			func(a *referrals.CommercialPaymentAuthorization) {
				a.Status = "coupon_created"
				a.CouponID = commercialReferralCouponID(a.RequestID)
			},
			false,
		},
		{
			"03_valid_submitted",
			func(a *referrals.CommercialPaymentAuthorization) {
				a.Status = "submitted"
				a.CouponID = commercialReferralCouponID(a.RequestID)
				a.SessionID = "cs_retry"
			},
			false,
		},
		{
			"04_wrong_account",
			func(a *referrals.CommercialPaymentAuthorization) {
				a.UserID = 99
			},
			true,
		},
		{
			"05_wrong_plan",
			func(a *referrals.CommercialPaymentAuthorization) {
				a.PlanID = 99
			},
			true,
		},
		{
			"06_wrong_customer",
			func(a *referrals.CommercialPaymentAuthorization) {
				a.CustomerID = "cus_other"
			},
			true,
		},
		{
			"07_wrong_price",
			func(a *referrals.CommercialPaymentAuthorization) {
				a.PriceID = "price_other"
			},
			true,
		},
		{
			"08_wrong_amount",
			func(a *referrals.CommercialPaymentAuthorization) {
				a.BaseAmountPence = 999
			},
			true,
		},
		{
			"09_expired",
			func(a *referrals.CommercialPaymentAuthorization) {
				a.ExpiresAt = now.Add(-time.Second)
			},
			true,
		},
		{
			"10_wrong_authorization_kind",
			func(a *referrals.CommercialPaymentAuthorization) {
				a.Kind = "renewal"
			},
			true,
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			authorization := fixture()
			tc.mutate(authorization)

			err := validateCommercialCheckoutRetry(
				authorization,
				1,
				2,
				"cus_retry",
				"price_retry",
				899,
				now,
			)

			if (err != nil) != tc.wantErr {
				t.Fatalf("unexpected retry result: %v", err)
			}
		})
	}
}
