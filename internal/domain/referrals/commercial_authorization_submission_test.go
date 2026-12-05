package referrals

import (
	"testing"
	"time"
)

func TestCommercialAuthorizationSubmission(t *testing.T) {
	now := time.Date(
		2027, 7, 1, 12, 0, 0, 0, time.UTC,
	)

	checkout := func() (
		*CommercialPaymentAuthorization,
		CommercialAuthorizationSubmission,
	) {
		authorization := &CommercialPaymentAuthorization{
			RequestID: "referral-request-001",
			RewardID:  100,
			UserID:    10,
			PlanID:    20,
			Kind:      "checkout",
			CouponID:  "coupon_Test",
			Status:    "coupon_created",
			ExpiresAt: now.Add(time.Hour),
		}

		submission := CommercialAuthorizationSubmission{
			UserID:    10,
			RequestID: "referral-request-001",
			CouponID:  "coupon_Test",
			SessionID: "cs_Test",
		}

		return authorization, submission
	}

	renewal := func() (
		*CommercialPaymentAuthorization,
		CommercialAuthorizationSubmission,
	) {
		authorization, submission := checkout()

		authorization.Kind = "renewal"
		authorization.SubscriptionID = "sub_Test"
		authorization.InvoiceID = "in_Test"

		submission.SessionID = ""
		submission.SubscriptionID = "sub_Test"
		submission.InvoiceID = "in_Test"

		return authorization, submission
	}

	reject := func(
		t *testing.T,
		authorization *CommercialPaymentAuthorization,
		submission CommercialAuthorizationSubmission,
	) {
		t.Helper()

		if validateCommercialSubmission(
			authorization, submission, now,
		) == nil {
			t.Fatal("invalid submission accepted")
		}
	}

	t.Run("01_valid_coupon_binding", func(t *testing.T) {
		if err := validateCommercialCouponBinding(
			10, "request-001", "coupon_Test",
		); err != nil {
			t.Fatal(err)
		}
	})

	t.Run("02_invalid_coupon_binding", func(t *testing.T) {
		cases := []struct {
			userID    uint
			requestID string
			couponID  string
		}{
			{0, "request-001", "coupon_Test"},
			{10, "", "coupon_Test"},
			{10, "invalid request", "coupon_Test"},
			{10, "request-001", ""},
			{10, "request-001", "invalid coupon"},
		}

		for _, entry := range cases {
			if validateCommercialCouponBinding(
				entry.userID,
				entry.requestID,
				entry.couponID,
			) == nil {
				t.Fatal("invalid coupon binding accepted")
			}
		}
	})

	t.Run("03_valid_checkout_submission", func(t *testing.T) {
		authorization, submission := checkout()

		if err := validateCommercialSubmission(
			authorization, submission, now,
		); err != nil {
			t.Fatal(err)
		}
	})

	t.Run("04_valid_renewal_submission", func(t *testing.T) {
		authorization, submission := renewal()

		if err := validateCommercialSubmission(
			authorization, submission, now,
		); err != nil {
			t.Fatal(err)
		}
	})

	t.Run("05_account_request_and_reward_binding", func(t *testing.T) {
		authorization, submission := checkout()
		submission.UserID++
		reject(t, authorization, submission)

		authorization, submission = checkout()
		submission.RequestID = "other-request"
		reject(t, authorization, submission)

		authorization, submission = checkout()
		authorization.RewardID = 0
		reject(t, authorization, submission)

		authorization, submission = checkout()
		reject(t, nil, submission)
	})

	t.Run("06_coupon_substitution_rejection", func(t *testing.T) {
		authorization, submission := checkout()
		submission.CouponID = "coupon_Other"
		reject(t, authorization, submission)

		authorization, submission = checkout()
		authorization.CouponID = ""
		reject(t, authorization, submission)
	})

	t.Run("07_expired_and_terminal_authorizations", func(t *testing.T) {
		authorization, submission := checkout()
		authorization.ExpiresAt = now
		reject(t, authorization, submission)

		for _, status := range []string{
			"reserved", "paid", "expired", "failed", "unknown",
		} {
			authorization, submission = checkout()
			authorization.Status = status
			reject(t, authorization, submission)
		}
	})

	t.Run("08_checkout_renewal_separation", func(t *testing.T) {
		authorization, submission := checkout()
		submission.SubscriptionID = "sub_Test"
		reject(t, authorization, submission)

		authorization, submission = checkout()
		submission.InvoiceID = "in_Test"
		reject(t, authorization, submission)

		authorization, submission = checkout()
		submission.SessionID = "in_Test"
		reject(t, authorization, submission)

		authorization, submission = renewal()
		submission.SessionID = "cs_Test"
		reject(t, authorization, submission)
	})

	t.Run("09_renewal_identity_binding", func(t *testing.T) {
		authorization, submission := renewal()
		submission.SubscriptionID = "sub_Other"
		reject(t, authorization, submission)

		authorization, submission = renewal()
		submission.InvoiceID = "in_Other"
		reject(t, authorization, submission)
	})

	t.Run("10_exact_submission_replay", func(t *testing.T) {
		authorization, submission := checkout()
		authorization.Status = "submitted"
		authorization.SessionID = submission.SessionID

		if err := validateCommercialSubmission(
			authorization, submission, now,
		); err != nil {
			t.Fatal(err)
		}

		submission.SessionID = "cs_Other"
		reject(t, authorization, submission)

		authorization, submission = renewal()
		authorization.Status = "submitted"

		if err := validateCommercialSubmission(
			authorization, submission, now,
		); err != nil {
			t.Fatal(err)
		}

		submission.InvoiceID = "in_Other"
		reject(t, authorization, submission)
	})
}
