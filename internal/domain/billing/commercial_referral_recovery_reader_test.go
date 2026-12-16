package billing

import (
	"context"
	"errors"
	"strings"
	"testing"
)

func TestCommercialReferralRecoveryReader(t *testing.T) {
	if commercialReferralBillingReleased {
		t.Skip("Historical disabled-gate configuration only")
	}

	if commercialReferralBillingReleased {
		t.Fatal("financial release gate must remain closed")
	}

	cases := []struct {
		name      string
		repo      *SQLRepository
		userID    uint
		requestID string
	}{
		{"01_empty_identity", &SQLRepository{}, 0, ""},
		{"02_valid_identity", &SQLRepository{}, 10, "request_test"},
		{"03_missing_account", &SQLRepository{}, 0, "request_test"},
		{"04_missing_request", &SQLRepository{}, 10, ""},
		{"05_nil_repository", nil, 10, "request_test"},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			result, err := tc.repo.GetCommercialReferralRecoveryAuthorization(
				context.Background(),
				tc.userID,
				tc.requestID,
			)

			if result != nil ||
				!errors.Is(err, errCommercialReferralBillingNotReady) {
				t.Fatalf("expected closed gate, got %v %v", result, err)
			}
		})
	}
}

func TestCommercialReferralRecoveryReaderSQL(t *testing.T) {
	cases := []struct {
		name     string
		fragment string
	}{
		{"06_request_binding", "WHERE request_id = $1"},
		{"07_account_binding", "AND user_id = $2"},
		{"08_reserved_and_coupon", "'reserved',\n      'coupon_created'"},
		{"09_submitted_and_expired", "'submitted',\n      'expired'"},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if !strings.Contains(commercialReferralRecoverySelect, tc.fragment) {
				t.Fatalf("missing recovery SQL condition: %s", tc.fragment)
			}
		})
	}

	t.Run("10_paid_excluded", func(t *testing.T) {
		if strings.Contains(commercialReferralRecoverySelect, "'paid'") {
			t.Fatal("paid authorization must not be recoverable")
		}
	})
}
