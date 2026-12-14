package billing

import (
	"context"
	"errors"
	"testing"

	"github.com/rodrigueghenda/jobira/internal/domain/referrals"
)

func TestCommercialReferralRecoveryBridge(t *testing.T) {
	if commercialReferralBillingReleased {
		t.Skip("Historical disabled-gate configuration only")
	}

	if commercialReferralBillingReleased {
		t.Fatal("financial release gate must remain closed")
	}

	cases := []struct {
		name     string
		repo     *SQLRepository
		evidence referrals.CommercialAuthorizationRecoveryEvidence
	}{
		{
			name: "01_empty_evidence",
			repo: &SQLRepository{},
		},
		{
			name: "02_claimed_verified_evidence",
			repo: &SQLRepository{},
			evidence: referrals.CommercialAuthorizationRecoveryEvidence{
				StripeVerified:    true,
				PaymentImpossible: true,
				CouponUnusable:    true,
			},
		},
		{
			name: "03_bound_account_and_reward",
			repo: &SQLRepository{},
			evidence: referrals.CommercialAuthorizationRecoveryEvidence{
				UserID:            10,
				RewardID:          100,
				RequestID:         "test-request",
				CustomerID:        "cus_test",
				StripeVerified:    true,
				PaymentImpossible: true,
				CouponUnusable:    true,
			},
		},
		{
			name: "04_nil_repository",
			repo: nil,
		},
		{
			name: "05_unverified_payment",
			repo: &SQLRepository{},
			evidence: referrals.CommercialAuthorizationRecoveryEvidence{
				UserID:            10,
				RewardID:          100,
				PaymentImpossible: false,
			},
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			err := tc.repo.RecoverCommercialPaymentAuthorization(
				context.Background(), tc.evidence,
			)

			if !errors.Is(err, errCommercialReferralBillingNotReady) {
				t.Fatalf("expected closed release gate, got %v", err)
			}
		})
	}
}
