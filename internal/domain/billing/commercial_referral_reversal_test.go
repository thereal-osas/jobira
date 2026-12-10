package billing

import (
	"context"
	"errors"
	"testing"

	"github.com/rodrigueghenda/jobira/internal/domain/referrals"
)

type commercialReversalTestRepository struct {
	calls int
	err   error
}

func (r *commercialReversalTestRepository) ReverseCommercialReferralPayment(
	ctx context.Context,
	evidence referrals.CommercialPaymentReversalEvidence,
) (referrals.CommercialPaymentReversalResult, error) {
	r.calls++

	return referrals.CommercialPaymentReversalResult{}, r.err
}

func TestCommercialReferralReversalDispatch(t *testing.T) {
	valid := referrals.CommercialPaymentReversalEvidence{
		InvoiceID:      "in_verified",
		CustomerID:     "cus_verified",
		SubscriptionID: "sub_verified",
		FullyRefunded:  true,
		StripeVerified: true,
	}

	tests := []struct {
		name              string
		enabled           bool
		mutate            func(*referrals.CommercialPaymentReversalEvidence)
		repositoryMissing bool
		repositoryError   bool
		wantCalls         int
		wantError         bool
	}{
		{"gate_closed", false, nil, false, false, 0, false},
		{"full_refund", true, nil, false, false, 1, false},
		{"lost_dispute", true, func(e *referrals.CommercialPaymentReversalEvidence) {
			e.FullyRefunded = false
			e.DisputeLost = true
		}, false, false, 1, false},
		{"partial_refund", true, func(e *referrals.CommercialPaymentReversalEvidence) {
			e.FullyRefunded = false
		}, false, false, 0, false},
		{"unverified", true, func(e *referrals.CommercialPaymentReversalEvidence) {
			e.StripeVerified = false
		}, false, false, 0, true},
		{"invalid_invoice", true, func(e *referrals.CommercialPaymentReversalEvidence) {
			e.InvoiceID = ""
		}, false, false, 0, true},
		{"invalid_customer", true, func(e *referrals.CommercialPaymentReversalEvidence) {
			e.CustomerID = ""
		}, false, false, 0, true},
		{"invalid_subscription", true, func(e *referrals.CommercialPaymentReversalEvidence) {
			e.SubscriptionID = ""
		}, false, false, 0, true},
		{"missing_repository", true, nil, true, false, 0, true},
		{"repository_failure", true, nil, false, true, 1, true},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			evidence := valid

			if tc.mutate != nil {
				tc.mutate(&evidence)
			}

			mock := &commercialReversalTestRepository{}

			if tc.repositoryError {
				mock.err = errors.New("database unavailable")
			}

			var repository commercialReferralReversalRepository = mock

			if tc.repositoryMissing {
				repository = nil
			}

			err := dispatchCommercialReferralReversal(
				context.Background(),
				tc.enabled,
				repository,
				evidence,
			)

			if (err != nil) != tc.wantError {
				t.Fatalf("unexpected error: %v", err)
			}

			if mock.calls != tc.wantCalls {
				t.Fatalf("calls=%d want=%d", mock.calls, tc.wantCalls)
			}
		})
	}
}
