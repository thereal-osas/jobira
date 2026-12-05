package referrals

import (
	"testing"
	"time"
)

func TestCommercialAuthorizationRecovery(t *testing.T) {
	now := time.Date(2027, 7, 1, 12, 0, 0, 0, time.UTC)

	valid := func() (
		*CommercialPaymentAuthorization,
		CommercialAuthorizationRecoveryEvidence,
	) {
		authorization := &CommercialPaymentAuthorization{
			UserID:       10,
			RewardID:     100,
			PlanID:       20,
			RequestID:    "referral-request-001",
			Kind:         "checkout",
			CustomerID:   "cus_Test",
			CouponID:     "coupon_Test",
			SessionID:    "cs_Test",
			AuthorizedAt: now.Add(-2 * time.Hour),
			ExpiresAt:    now.Add(-time.Hour),
			Status:       "submitted",
		}

		evidence := CommercialAuthorizationRecoveryEvidence{
			UserID:            authorization.UserID,
			RewardID:          authorization.RewardID,
			RequestID:         authorization.RequestID,
			CustomerID:        authorization.CustomerID,
			CouponID:          authorization.CouponID,
			SessionID:         authorization.SessionID,
			VerifiedAt:        now.Add(-time.Minute),
			StripeVerified:    true,
			PaymentImpossible: true,
			CouponUnusable:    true,
		}

		return authorization, evidence
	}

	accept := func(
		t *testing.T,
		a *CommercialPaymentAuthorization,
		e CommercialAuthorizationRecoveryEvidence,
	) {
		t.Helper()

		if err := validateCommercialAuthorizationRecovery(
			a, e, now,
		); err != nil {
			t.Fatal(err)
		}
	}

	reject := func(
		t *testing.T,
		a *CommercialPaymentAuthorization,
		e CommercialAuthorizationRecoveryEvidence,
	) {
		t.Helper()

		if validateCommercialAuthorizationRecovery(
			a, e, now,
		) == nil {
			t.Fatal("unsafe recovery accepted")
		}
	}

	t.Run("01_verified_expired_checkout", func(t *testing.T) {
		a, e := valid()
		accept(t, a, e)
	})

	t.Run("02_verified_expired_renewal", func(t *testing.T) {
		a, e := valid()

		a.Kind = "renewal"
		a.SessionID = ""
		a.SubscriptionID = "sub_Test"
		a.InvoiceID = "in_Test"

		e.SessionID = ""
		e.SubscriptionID = a.SubscriptionID
		e.InvoiceID = a.InvoiceID

		accept(t, a, e)
	})

	t.Run("03_unverified_or_payable_attempt", func(t *testing.T) {
		a, e := valid()
		e.StripeVerified = false
		reject(t, a, e)

		a, e = valid()
		e.PaymentImpossible = false
		reject(t, a, e)

		a, e = valid()
		e.CouponUnusable = false
		reject(t, a, e)
	})

	t.Run("04_expiry_required", func(t *testing.T) {
		a, e := valid()
		a.ExpiresAt = now.Add(time.Hour)
		reject(t, a, e)

		a, e = valid()
		a.ExpiresAt = a.AuthorizedAt
		reject(t, a, e)

		a, e = valid()
		a.AuthorizedAt = time.Time{}
		reject(t, a, e)
	})

	t.Run("05_fresh_reconciliation_required", func(t *testing.T) {
		a, e := valid()
		e.VerifiedAt = now.Add(-6 * time.Minute)
		reject(t, a, e)

		a, e = valid()
		e.VerifiedAt = now.Add(time.Minute)
		reject(t, a, e)

		a, e = valid()
		e.VerifiedAt = time.Time{}
		reject(t, a, e)

		a, e = valid()
		a.ExpiresAt = now.Add(-30 * time.Second)
		reject(t, a, e)
	})

	t.Run("06_account_reward_and_request_binding", func(t *testing.T) {
		a, e := valid()
		e.UserID++
		reject(t, a, e)

		a, e = valid()
		e.RewardID++
		reject(t, a, e)

		a, e = valid()
		e.RequestID = "other-request"
		reject(t, a, e)

		a, e = valid()
		e.CustomerID = "cus_Other"
		reject(t, a, e)
	})

	t.Run("07_stripe_identity_binding", func(t *testing.T) {
		a, e := valid()
		e.CouponID = "coupon_Other"
		reject(t, a, e)

		a, e = valid()
		e.SessionID = "cs_Other"
		reject(t, a, e)

		a, e = valid()
		e.SubscriptionID = "sub_Other"
		reject(t, a, e)

		a, e = valid()
		e.InvoiceID = "in_Other"
		reject(t, a, e)
	})

	t.Run("08_paid_and_invalid_states", func(t *testing.T) {
		for _, status := range []string{
			"paid", "failed", "unknown",
		} {
			a, e := valid()
			a.Status = status
			reject(t, a, e)
		}

		a, e := valid()
		reject(t, nil, e)
		a.Kind = "unknown"
		reject(t, a, e)
	})

	t.Run("09_reserved_and_coupon_created_recovery", func(t *testing.T) {
		a, e := valid()
		a.Status = "reserved"
		a.CouponID = ""
		a.SessionID = ""
		e.CouponID = ""
		e.SessionID = ""

		accept(t, a, e)

		a, e = valid()
		a.Status = "coupon_created"
		a.SessionID = ""
		e.SessionID = ""

		accept(t, a, e)
	})

	t.Run("10_exact_recovery_replay", func(t *testing.T) {
		a, e := valid()
		a.Status = "expired"
		accept(t, a, e)

		e.RequestID = "new-reservation"
		reject(t, a, e)
	})
}
