package billing

import (
	"database/sql"
	"database/sql/driver"
	"errors"
	"testing"
)

func TestLaunchCheckoutSubmissionValidation(t *testing.T) {
	cases := []struct {
		name    string
		request string
		coupon  string
		mutate  func(*CheckoutSessionRecord)
		allowed bool
	}{
		{"valid_submission", "request1", "coupon1", nil, true},
		{"missing_request", "", "coupon1", nil, false},
		{"missing_coupon", "request1", "", nil, false},
		{"missing_user", "request1", "coupon1",
			func(r *CheckoutSessionRecord) { r.UserID = 0 }, false},
		{"missing_plan", "request1", "coupon1",
			func(r *CheckoutSessionRecord) { r.PlanID = 0 }, false},
		{"missing_customer", "request1", "coupon1",
			func(r *CheckoutSessionRecord) { r.StripeCustomerID = "" }, false},
		{"missing_session", "request1", "coupon1",
			func(r *CheckoutSessionRecord) { r.StripeSessionID = "" }, false},
		{"prebound_subscription", "request1", "coupon1",
			func(r *CheckoutSessionRecord) { r.StripeSubscriptionID = "sub_test" }, false},
		{"invalid_status", "request1", "coupon1",
			func(r *CheckoutSessionRecord) { r.Status = "completed" }, false},
		{"missing_price", "request1", "coupon1",
			func(r *CheckoutSessionRecord) { r.PurchaseStripePriceID = "" }, false},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			record := &CheckoutSessionRecord{
				UserID:                1,
				PlanID:                1,
				StripeCustomerID:      "cus_test",
				StripeSessionID:       "cs_test_session",
				PurchaseStripePriceID: "price_test",
				Status:                "created",
			}

			if tc.mutate != nil {
				tc.mutate(record)
			}

			actual := validLaunchCheckoutSubmission(
				tc.request,
				tc.coupon,
				record,
			)

			if actual != tc.allowed {
				t.Fatalf(
					"expected %v, received %v",
					tc.allowed,
					actual,
				)
			}
		})
	}

	t.Run("nil_record", func(t *testing.T) {
		if validLaunchCheckoutSubmission(
			"request1",
			"coupon1",
			nil,
		) {
			t.Fatal("nil record accepted")
		}
	})
}

func TestLaunchPaymentWriteValidation(t *testing.T) {
	cases := []struct {
		name    string
		result  sql.Result
		err     error
		allowed bool
	}{
		{"exactly_one", driver.RowsAffected(1), nil, true},
		{"zero_rows", driver.RowsAffected(0), nil, false},
		{"multiple_rows", driver.RowsAffected(2), nil, false},
		{"database_error", nil, errors.New("database error"), false},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			err := requireLaunchPaymentWrite(
				tc.result,
				tc.err,
			)

			if (err == nil) != tc.allowed {
				t.Fatalf("unexpected result: %v", err)
			}
		})
	}
}
