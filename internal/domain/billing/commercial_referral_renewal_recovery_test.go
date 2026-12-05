package billing

import (
	"context"
	"errors"
	"testing"

	"github.com/stripe/stripe-go/v86"
)

type renewalRecoveryLookupStub struct {
	userID    uint
	requestID string
	err       error
	calls     int
}

func (s *renewalRecoveryLookupStub) FindCommercialReferralRenewalRecovery(
	ctx context.Context,
	invoiceID string,
) (uint, string, error) {
	s.calls++
	return s.userID, s.requestID, s.err
}

func TestCommercialRenewalRecoveryDispatch(t *testing.T) {
	failure := errors.New("recovery unavailable")

	cases := []struct {
		name         string
		enabled      bool
		invoiceID    string
		status       string
		userID       uint
		requestID    string
		lookupErr    error
		recoveryErr  error
		wantLookup   int
		wantRecovery int
		wantErr      bool
	}{
		{
			"01_closed_gate",
			false, "in_test", "void", 1, "request_1",
			nil, nil, 0, 0, false,
		},
		{
			"02_ordinary_invoice",
			true, "in_test", "void", 0, "",
			nil, nil, 1, 0, false,
		},
		{
			"03_commercial_invoice",
			true, "in_test", "void", 1, "request_1",
			nil, nil, 1, 1, false,
		},
		{
			"04_already_recovered",
			true, "in_test", "void", 0, "",
			nil, nil, 1, 0, false,
		},
		{
			"05_invalid_invoice",
			true, "invalid", "void", 1, "request_1",
			nil, nil, 0, 0, true,
		},
		{
			"06_nonterminal_invoice",
			true, "in_test", "open", 1, "request_1",
			nil, nil, 0, 0, true,
		},
		{
			"07_lookup_failure",
			true, "in_test", "void", 0, "",
			failure, nil, 1, 0, true,
		},
		{
			"08_missing_user",
			true, "in_test", "void", 0, "request_1",
			nil, nil, 1, 0, true,
		},
		{
			"09_missing_request",
			true, "in_test", "void", 1, "",
			nil, nil, 1, 0, true,
		},
		{
			"10_recovery_failure",
			true, "in_test", "void", 1, "request_1",
			nil, failure, 1, 1, true,
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			lookup := &renewalRecoveryLookupStub{
				userID:    tc.userID,
				requestID: tc.requestID,
				err:       tc.lookupErr,
			}

			invoice := &stripe.Invoice{
				ID:     tc.invoiceID,
				Status: stripe.InvoiceStatus(tc.status),
			}

			recoveryCalls := 0

			recover := func(
				ctx context.Context,
				userID uint,
				requestID string,
			) error {
				recoveryCalls++

				if userID != tc.userID ||
					requestID != tc.requestID {
					t.Fatal("incorrect recovery identity")
				}

				return tc.recoveryErr
			}

			err := dispatchCommercialRenewalRecovery(
				context.Background(),
				tc.enabled,
				invoice,
				lookup,
				recover,
			)

			if (err != nil) != tc.wantErr {
				t.Fatalf("unexpected error: %v", err)
			}

			if lookup.calls != tc.wantLookup {
				t.Fatalf(
					"lookup calls: got %d want %d",
					lookup.calls, tc.wantLookup,
				)
			}

			if recoveryCalls != tc.wantRecovery {
				t.Fatalf(
					"recovery calls: got %d want %d",
					recoveryCalls, tc.wantRecovery,
				)
			}
		})
	}
}
