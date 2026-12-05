package billing

import (
	"testing"
	"time"
)

func TestLaunchPaidCheckoutRequest(t *testing.T) {
	start := time.Date(
		2027, 5, 1, 0, 0, 0, 0, time.UTC,
	)

	cases := []struct {
		name    string
		mutate  func(*launchPaidCheckoutRequest)
		allowed bool
	}{
		{"valid_request", nil, true},

		{"missing_session",
			func(r *launchPaidCheckoutRequest) {
				r.SessionID = ""
			}, false},

		{"invalid_session",
			func(r *launchPaidCheckoutRequest) {
				r.SessionID = "sub_test"
			}, false},

		{"missing_user",
			func(r *launchPaidCheckoutRequest) {
				r.UserID = 0
			}, false},

		{"missing_plan",
			func(r *launchPaidCheckoutRequest) {
				r.PlanID = 0
			}, false},

		{"missing_period_start",
			func(r *launchPaidCheckoutRequest) {
				r.PeriodStart = time.Time{}
			}, false},

		{"missing_period_end",
			func(r *launchPaidCheckoutRequest) {
				r.PeriodEnd = time.Time{}
			}, false},

		{"reversed_period",
			func(r *launchPaidCheckoutRequest) {
				r.PeriodEnd =
					r.PeriodStart.Add(-time.Hour)
			}, false},

		{"zero_length_period",
			func(r *launchPaidCheckoutRequest) {
				r.PeriodEnd = r.PeriodStart
			}, false},

		{"missing_payment_request",
			func(r *launchPaidCheckoutRequest) {
				r.Evidence.RequestID = ""
			}, false},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			request := launchPaidCheckoutRequest{
				SessionID:   "cs_test",
				UserID:      1,
				PlanID:      1,
				PeriodStart: start,
				PeriodEnd:   start.AddDate(0, 1, 0),
				Evidence: launchPaidInvoiceEvidence{
					RequestID: "launch_test",
				},
			}

			if tc.mutate != nil {
				tc.mutate(&request)
			}

			err := validateLaunchPaidCheckoutRequest(
				request,
			)

			if (err == nil) != tc.allowed {
				t.Fatalf(
					"expected allowed=%v, got %v",
					tc.allowed,
					err,
				)
			}
		})
	}
}
