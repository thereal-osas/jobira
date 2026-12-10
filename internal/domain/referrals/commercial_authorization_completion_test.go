package referrals

import (
	"testing"
	"time"
)

func TestCommercialPaidAuthorization(t *testing.T) {
	now := time.Date(
		2027, 7, 1, 12, 0, 0, 0, time.UTC,
	)

	valid := func() (
		*CommercialPaymentAuthorization,
		CommercialPaidAuthorizationEvidence,
	) {
		authorization := &CommercialPaymentAuthorization{
			RequestID:           "referral-request-001",
			RewardID:            100,
			UserID:              10,
			PlanID:              20,
			Kind:                "checkout",
			CustomerID:          "cus_Test",
			PriceID:             "price_Test",
			ProductID:           "prod_Test",
			CouponID:            "coupon_Test",
			SessionID:           "cs_Test",
			BaseAmountPence:     899,
			DiscountAmountPence: 180,
			PayableAmountPence:  719,
			AuthorizedAt:        now.Add(-time.Hour),
			ExpiresAt:           now.Add(time.Hour),
			Status:              "submitted",
		}

		evidence := CommercialPaidAuthorizationEvidence{
			RequestID:           authorization.RequestID,
			RewardID:            authorization.RewardID,
			CouponID:            authorization.CouponID,
			SessionID:           authorization.SessionID,
			ProductID:           authorization.ProductID,
			BaseAmountPence:     899,
			DiscountAmountPence: 180,
			Verified:            true,
			Payment: CommercialSubscriptionPayment{
				UserID:          10,
				PlanID:          20,
				InvoiceID:       "in_Test",
				CustomerID:      "cus_Test",
				SubscriptionID:  "sub_Test",
				PriceID:         "price_Test",
				AccountFamily:   "solo",
				BillingInterval: "monthly",
				Currency:        "gbp",
				AmountPaidPence: 719,
				PaidAt:          now.Add(-time.Minute),
			},
		}

		return authorization, evidence
	}

	accept := func(
		t *testing.T,
		a *CommercialPaymentAuthorization,
		e CommercialPaidAuthorizationEvidence,
	) {
		t.Helper()

		if err := validateCommercialPaidAuthorization(
			a, e, now,
		); err != nil {
			t.Fatal(err)
		}
	}

	reject := func(
		t *testing.T,
		a *CommercialPaymentAuthorization,
		e CommercialPaidAuthorizationEvidence,
	) {
		t.Helper()

		if validateCommercialPaidAuthorization(
			a, e, now,
		) == nil {
			t.Fatal("invalid paid authorization accepted")
		}
	}

	t.Run("01_verified_checkout_payment", func(t *testing.T) {
		a, e := valid()
		accept(t, a, e)
	})

	t.Run("02_verified_renewal_payment", func(t *testing.T) {
		a, e := valid()
		a.Kind = "renewal"
		a.SessionID = ""
		a.SubscriptionID = e.Payment.SubscriptionID
		a.InvoiceID = e.Payment.InvoiceID
		e.SessionID = ""

		accept(t, a, e)

		e.Payment.InvoiceID = "in_Other"
		reject(t, a, e)
	})

	t.Run("03_unverified_payment_rejection", func(t *testing.T) {
		a, e := valid()
		e.Verified = false
		reject(t, a, e)

		a, e = valid()
		reject(t, nil, e)
	})

	t.Run("04_account_plan_and_reward_binding", func(t *testing.T) {
		a, e := valid()
		e.Payment.UserID++
		reject(t, a, e)

		a, e = valid()
		e.Payment.PlanID++
		reject(t, a, e)

		a, e = valid()
		e.RewardID++
		reject(t, a, e)

		a, e = valid()
		e.RequestID = "other-request"
		reject(t, a, e)
	})

	t.Run("05_stripe_identity_binding", func(t *testing.T) {
		a, e := valid()
		e.Payment.CustomerID = "cus_Other"
		reject(t, a, e)

		a, e = valid()
		e.Payment.PriceID = "price_Other"
		reject(t, a, e)

		a, e = valid()
		e.ProductID = "prod_Other"
		reject(t, a, e)

		a, e = valid()
		e.CouponID = "coupon_Other"
		reject(t, a, e)

		a, e = valid()
		e.SessionID = "cs_Other"
		reject(t, a, e)
	})

	t.Run("06_exact_financial_amounts", func(t *testing.T) {
		a, e := valid()
		e.Payment.AmountPaidPence--
		reject(t, a, e)

		a, e = valid()
		e.DiscountAmountPence++
		reject(t, a, e)

		a, e = valid()
		e.BaseAmountPence++
		reject(t, a, e)

		a, e = valid()
		a.PayableAmountPence++
		reject(t, a, e)
	})

	t.Run("07_currency_interval_and_family", func(t *testing.T) {
		a, e := valid()
		e.Payment.Currency = "usd"
		reject(t, a, e)

		a, e = valid()
		e.Payment.BillingInterval = "annual"
		reject(t, a, e)

		a, e = valid()
		e.Payment.AccountFamily = "household"
		reject(t, a, e)
	})

	t.Run("08_payment_timestamp_boundaries", func(t *testing.T) {
		a, e := valid()
		e.Payment.PaidAt =
			a.AuthorizedAt.Add(-time.Second)
		reject(t, a, e)

		a, e = valid()
		e.Payment.PaidAt = now.Add(time.Second)
		reject(t, a, e)

		a, e = valid()
		a.ExpiresAt = e.Payment.PaidAt
		reject(t, a, e)

		a, e = valid()
		a.ExpiresAt = now.Add(-time.Second)
		accept(t, a, e)
	})

	t.Run("09_invalid_authorization_states", func(t *testing.T) {
		for _, status := range []string{
			"reserved", "coupon_created", "expired",
			"failed", "unknown",
		} {
			a, e := valid()
			a.Status = status
			reject(t, a, e)
		}
	})

	t.Run("10_exact_paid_replay", func(t *testing.T) {
		a, e := valid()
		a.Status = "paid"
		a.InvoiceID = e.Payment.InvoiceID
		a.SubscriptionID = e.Payment.SubscriptionID

		accept(t, a, e)

		e.Payment.InvoiceID = "in_Other"
		reject(t, a, e)

		a, e = valid()
		a.Status = "paid"
		a.InvoiceID = e.Payment.InvoiceID
		a.SubscriptionID = "sub_Other"
		reject(t, a, e)
	})
}
