package billing

import (
	"testing"
	"time"

	"github.com/stripe/stripe-go/v86"
)

func TestLaunchCheckoutExecutionGate(t *testing.T) {
	cases := []struct {
		name    string
		amount  int64
		allowed bool
	}{
		{"normal_checkout", 0, true},
		{"discount_gate_policy", 180, launchDiscountCheckoutReleased},
		{"negative_discount", -1, false},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			err := validateLaunchCheckoutExecutionGate(tc.amount)

			if (err == nil) != tc.allowed {
				t.Fatalf("unexpected gate result: %v", err)
			}
		})
	}
}

func TestLaunchCheckoutExpiration(t *testing.T) {
	now := time.Date(
		2027, 6, 1, 12, 0, 0, 0, time.UTC,
	)

	cases := []struct {
		name     string
		deadline time.Time
		allowed  bool
		expected time.Time
	}{
		{
			"normal_expiry",
			now.Add(48 * time.Hour),
			true,
			now.Add(24*time.Hour - time.Minute),
		},
		{
			"deadline_limited",
			now.Add(2 * time.Hour),
			true,
			now.Add(119 * time.Minute),
		},
		{
			"minimum_safe_window",
			now.Add(36 * time.Minute),
			true,
			now.Add(35 * time.Minute),
		},
		{
			"exact_safety_boundary",
			now.Add(35 * time.Minute),
			false,
			time.Time{},
		},
		{
			"insufficient_window",
			now.Add(30 * time.Minute),
			false,
			time.Time{},
		},
		{
			"expired_promotion",
			now.Add(-time.Second),
			false,
			time.Time{},
		},
		{
			"missing_deadline",
			time.Time{},
			false,
			time.Time{},
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			expires, err := launchCheckoutExpiration(
				now,
				tc.deadline,
			)

			if (err == nil) != tc.allowed {
				t.Fatalf("unexpected expiration result: %v", err)
			}

			if tc.allowed && expires != tc.expected.Unix() {
				t.Fatalf(
					"expected %d, got %d",
					tc.expected.Unix(),
					expires,
				)
			}
		})
	}
}

func TestLaunchCheckoutReturnedEvidence(t *testing.T) {
	deadline := time.Date(
		2027, 7, 1, 0, 0, 0, 0, time.UTC,
	)

	expires := deadline.Add(-time.Hour).Unix()

	authorization := launchInvoiceAuthorization{
		BaseAmountPence:     899,
		DiscountAmountPence: 180,
		PayableAmountPence:  719,
		DiscountEndsAt:      &deadline,
	}

	cases := []struct {
		name    string
		mutate  func(*stripe.CheckoutSession)
		allowed bool
	}{
		{"valid_checkout", nil, true},
		{"missing_session_id",
			func(s *stripe.CheckoutSession) { s.ID = "" }, false},
		{"wrong_session_id",
			func(s *stripe.CheckoutSession) { s.ID = "sub_test" }, false},
		{"insecure_url",
			func(s *stripe.CheckoutSession) {
				s.URL = "http://checkout.stripe.com/test"
			}, false},
		{"foreign_url",
			func(s *stripe.CheckoutSession) {
				s.URL = "https://example.com/checkout"
			}, false},
		{"wrong_mode",
			func(s *stripe.CheckoutSession) { s.Mode = "payment" }, false},
		{"closed_session",
			func(s *stripe.CheckoutSession) { s.Status = "expired" }, false},
		{"missing_customer",
			func(s *stripe.CheckoutSession) { s.Customer = nil }, false},
		{"wrong_customer",
			func(s *stripe.CheckoutSession) {
				s.Customer.ID = "cus_other"
			}, false},
		{"wrong_request",
			func(s *stripe.CheckoutSession) {
				s.Metadata["launch_request_id"] = "other"
			}, false},
		{"missing_metadata",
			func(s *stripe.CheckoutSession) { s.Metadata = nil }, false},
		{"wrong_currency",
			func(s *stripe.CheckoutSession) { s.Currency = "usd" }, false},
		{"wrong_subtotal",
			func(s *stripe.CheckoutSession) { s.AmountSubtotal = 900 }, false},
		{"wrong_total",
			func(s *stripe.CheckoutSession) { s.AmountTotal = 720 }, false},
		{"wrong_discount",
			func(s *stripe.CheckoutSession) {
				s.TotalDetails.AmountDiscount = 179
			}, false},
		{"unexpected_tax",
			func(s *stripe.CheckoutSession) {
				s.TotalDetails.AmountTax = 1
			}, false},
		{"missing_total_details",
			func(s *stripe.CheckoutSession) { s.TotalDetails = nil }, false},
		{"wrong_expiration",
			func(s *stripe.CheckoutSession) { s.ExpiresAt++ }, false},
		{"expiration_at_deadline",
			func(s *stripe.CheckoutSession) {
				s.ExpiresAt = deadline.Unix()
			}, false},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			session := &stripe.CheckoutSession{
				ID:     "cs_test_launch",
				URL:    "https://checkout.stripe.com/test",
				Mode:   "subscription",
				Status: "open",
				Customer: &stripe.Customer{
					ID: "cus_test",
				},
				Metadata: map[string]string{
					"launch_request_id": "launch_test",
				},
				Currency:       "gbp",
				AmountSubtotal: 899,
				AmountTotal:    719,
				TotalDetails: &stripe.CheckoutSessionTotalDetails{
					AmountDiscount: 180,
					AmountTax:      0,
				},
				ExpiresAt: expires,
			}

			if tc.mutate != nil {
				tc.mutate(session)
			}

			err := verifyLaunchCheckoutSession(
				session,
				"cus_test",
				"launch_test",
				authorization,
				expires,
			)

			if (err == nil) != tc.allowed {
				t.Fatalf("unexpected evidence result: %v", err)
			}
		})
	}

	t.Run("nil_session", func(t *testing.T) {
		if verifyLaunchCheckoutSession(
			nil,
			"cus_test",
			"launch_test",
			authorization,
			expires,
		) == nil {
			t.Fatal("nil checkout session accepted")
		}
	})
}
