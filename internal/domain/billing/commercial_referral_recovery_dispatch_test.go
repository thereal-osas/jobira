package billing

import (
	"context"
	"errors"
	"testing"
)

type commercialRecoveryDispatchStub struct {
	userID    uint
	requestID string
	err       error
	calls     int
	sessionID string
}

func (r *commercialRecoveryDispatchStub) FindCommercialReferralCheckoutRecovery(
	ctx context.Context,
	sessionID string,
) (uint, string, error) {
	r.calls++
	r.sessionID = sessionID

	return r.userID, r.requestID, r.err
}

func TestCommercialCheckoutRecoveryDispatch(t *testing.T) {
	failure := errors.New("controlled recovery failure")

	cases := []struct {
		name          string
		enabled       bool
		sessionID     string
		userID        uint
		requestID     string
		lookupErr     error
		recoveryErr   error
		expectedErr   error
		lookupCalls   int
		recoveryCalls int
	}{
		{
			name:      "01_release_gate_closed",
			sessionID: "cs_Test",
		},
		{
			name:        "02_ordinary_checkout",
			enabled:     true,
			sessionID:   "cs_Test",
			lookupCalls: 1,
		},
		{
			name:          "03_commercial_checkout",
			enabled:       true,
			sessionID:     "cs_Test",
			userID:        10,
			requestID:     "request_10",
			lookupCalls:   1,
			recoveryCalls: 1,
		},
		{
			name:        "04_already_recovered_checkout",
			enabled:     true,
			sessionID:   "cs_Test",
			lookupCalls: 1,
		},
		{
			name:        "05_invalid_session",
			enabled:     true,
			sessionID:   "in_Test",
			expectedErr: ErrWebhookInvalid,
		},
		{
			name:        "06_lookup_failure",
			enabled:     true,
			sessionID:   "cs_Test",
			lookupErr:   failure,
			expectedErr: failure,
			lookupCalls: 1,
		},
		{
			name:        "07_missing_account",
			enabled:     true,
			sessionID:   "cs_Test",
			requestID:   "request_10",
			expectedErr: ErrWebhookInvalid,
			lookupCalls: 1,
		},
		{
			name:        "08_missing_request",
			enabled:     true,
			sessionID:   "cs_Test",
			userID:      10,
			expectedErr: ErrWebhookInvalid,
			lookupCalls: 1,
		},
		{
			name:          "09_recovery_failure_propagated",
			enabled:       true,
			sessionID:     "cs_Test",
			userID:        10,
			requestID:     "request_10",
			recoveryErr:   failure,
			expectedErr:   failure,
			lookupCalls:   1,
			recoveryCalls: 1,
		},
		{
			name:        "10_empty_session",
			enabled:     true,
			expectedErr: ErrWebhookInvalid,
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			lookup := &commercialRecoveryDispatchStub{
				userID:    tc.userID,
				requestID: tc.requestID,
				err:       tc.lookupErr,
			}

			recoveryCalls := 0

			reconcile := func(
				ctx context.Context,
				userID uint,
				requestID string,
			) error {
				recoveryCalls++

				if userID != tc.userID ||
					requestID != tc.requestID {
					t.Fatal("incorrect persisted authorization binding")
				}

				return tc.recoveryErr
			}

			err := dispatchCommercialCheckoutRecovery(
				context.Background(),
				tc.enabled,
				tc.sessionID,
				lookup,
				reconcile,
			)

			if !errors.Is(err, tc.expectedErr) {
				t.Fatalf("expected %v, got %v", tc.expectedErr, err)
			}

			if lookup.calls != tc.lookupCalls ||
				recoveryCalls != tc.recoveryCalls {
				t.Fatalf(
					"unexpected calls: lookup=%d recovery=%d",
					lookup.calls,
					recoveryCalls,
				)
			}

			if lookup.calls > 0 &&
				lookup.sessionID != tc.sessionID {
				t.Fatal("incorrect checkout session binding")
			}
		})
	}
}
