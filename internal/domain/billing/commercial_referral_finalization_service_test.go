package billing

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/rodrigueghenda/jobira/internal/domain/referrals"
)

func TestCommercialReferralFinalizationServiceBinding(t *testing.T) {
	now := time.Date(2027, 7, 1, 12, 0, 0, 0, time.UTC)

	valid := func() referrals.CommercialPaymentAuthorization {
		a := referrals.CommercialPaymentAuthorization{
			UserID:              10,
			RewardID:            20,
			PlanID:              30,
			RequestID:           "renewal-service-request",
			Kind:                "renewal",
			CustomerID:          "cus_Test",
			SubscriptionID:      "sub_Test",
			InvoiceID:           "in_Test",
			PriceID:             "price_Test",
			ProductID:           "prod_Test",
			BaseAmountPence:     899,
			DiscountAmountPence: 180,
			PayableAmountPence:  719,
			AuthorizedAt:        now.Add(-time.Minute),
			ExpiresAt:           now.Add(time.Hour),
			Status:              "submitted",
		}

		a.CouponID = commercialReferralCouponID(a.RequestID)

		return a
	}

	cases := []struct {
		name    string
		mutate  func(*referrals.CommercialPaymentAuthorization)
		allowed bool
	}{
		{"01_valid_persisted_binding", nil, true},

		{"02_wrong_account", func(a *referrals.CommercialPaymentAuthorization) {
			a.UserID++
		}, false},

		{"03_wrong_reward", func(a *referrals.CommercialPaymentAuthorization) {
			a.RewardID++
		}, false},

		{"04_wrong_plan", func(a *referrals.CommercialPaymentAuthorization) {
			a.PlanID++
		}, false},

		{"05_wrong_invoice", func(a *referrals.CommercialPaymentAuthorization) {
			a.InvoiceID = "in_Other"
		}, false},

		{"06_wrong_coupon", func(a *referrals.CommercialPaymentAuthorization) {
			a.CouponID = "coupon_Other"
		}, false},

		{"07_wrong_amount", func(a *referrals.CommercialPaymentAuthorization) {
			a.PayableAmountPence++
		}, false},

		{"08_wrong_expiry", func(a *referrals.CommercialPaymentAuthorization) {
			a.ExpiresAt = a.ExpiresAt.Add(time.Hour)
		}, false},

		{"09_not_submitted", func(a *referrals.CommercialPaymentAuthorization) {
			a.Status = "coupon_created"
		}, false},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			expected := valid()
			persisted := expected

			// The caller may still hold the pre-submission
			// state while the database records submission.
			expected.Status = "coupon_created"

			if err := verifyCommercialReferralFinalizationBinding(
				&expected, &persisted,
			); err != nil {
				t.Fatalf("valid baseline rejected: %v", err)
			}

			if tc.mutate != nil {
				tc.mutate(&persisted)
			}

			err := verifyCommercialReferralFinalizationBinding(
				&expected, &persisted,
			)

			if (err == nil) != tc.allowed {
				t.Fatalf("expected allowed=%v, got %v", tc.allowed, err)
			}
		})
	}

	t.Run("10_service_release_gate", func(t *testing.T) {
		if commercialReferralBillingReleased {
			t.Skip("Historical disabled-gate configuration only")
		}

		if commercialReferralBillingReleased {
			t.Fatal("financial release gate opened prematurely")
		}

		service := new(Service)
		a := valid()

		err := service.finalizeCommercialReferralRenewal(
			context.Background(), &a,
		)

		if !errors.Is(err, errCommercialReferralBillingNotReady) {
			t.Fatalf("release gate not enforced: %v", err)
		}
	})
}
