package billing

import (
	"context"
	"errors"
	"testing"
)

func TestCommercialReconciliationDispatch(t *testing.T) {
	failure := errors.New("acceptance failure")

	cases := []struct {
		name          string
		enabled       bool
		event         string
		processErr    error
		recoveryErr   error
		expectedCalls int
		expectedErr   error
	}{
		{"gate_closed", false, "invoice.paid", nil, nil, 0, nil},
		{"paid_invoice", true, "invoice.paid", nil, nil, 1, nil},
		{"void_invoice", true, "invoice.voided", nil, nil, 1, nil},
		{"expired_checkout", true, "checkout.session.expired", nil, nil, 1, nil},
		{"refund", true, "charge.refunded", nil, nil, 1, nil},
		{"closed_dispute", true, "charge.dispute.closed", nil, nil, 1, nil},
		{"unrelated_event", true, "customer.updated", nil, nil, 0, nil},
		{"billing_failure", true, "invoice.paid", failure, nil, 0, failure},
		{"recovery_failure", true, "invoice.paid", nil, failure, 1, failure},
		{"unknown_event", true, "", nil, nil, 0, nil},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			processed := 0
			recovered := 0

			err := dispatchCommercialReconciliation(
				context.Background(),
				tc.enabled,
				tc.event,
				func(context.Context) error {
					processed++
					return tc.processErr
				},
				func(context.Context) error {
					if processed != 1 {
						t.Fatal("Recovery ran before billing")
					}

					recovered++
					return tc.recoveryErr
				},
			)

			if processed != 1 ||
				recovered != tc.expectedCalls ||
				!errors.Is(err, tc.expectedErr) {
				t.Fatalf(
					"processed=%d recovered=%d error=%v",
					processed, recovered, err,
				)
			}
		})
	}
}
