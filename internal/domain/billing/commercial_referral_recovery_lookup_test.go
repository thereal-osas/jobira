package billing

import (
	"context"
	"errors"
	"strings"
	"testing"
)

func TestCommercialReferralRecoveryLookup(t *testing.T) {
	cases := []struct {
		name       string
		repository *SQLRepository
		sessionID  string
	}{
		{"ordinary checkout", &SQLRepository{}, "cs_test_ordinary"},
		{"commercial checkout", &SQLRepository{}, "cs_test_commercial"},
		{"empty session", &SQLRepository{}, ""},
		{"invalid session", &SQLRepository{}, "in_invalid"},
		{"nil repository", nil, "cs_test_commercial"},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			userID, requestID, err :=
				tc.repository.FindCommercialReferralCheckoutRecovery(
					context.Background(),
					tc.sessionID,
				)

			if !errors.Is(err, errCommercialReferralBillingNotReady) ||
				userID != 0 || requestID != "" {
				t.Fatalf(
					"expected closed release gate; got %d %q %v",
					userID, requestID, err,
				)
			}
		})
	}
}

func TestCommercialReferralRecoveryLookupSQL(t *testing.T) {
	required := []string{
		"SELECT user_id, request_id",
		"FROM commercial_referral_payment_authorizations",
		"stripe_session_id = $1",
		"authorization_kind = 'checkout'",
		"status = 'submitted'",
	}

	for _, fragment := range required {
		t.Run(fragment, func(t *testing.T) {
			if !strings.Contains(
				commercialReferralCheckoutRecoverySQL,
				fragment,
			) {
				t.Fatalf("missing SQL restriction: %s", fragment)
			}
		})
	}
}
