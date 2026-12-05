package referrals

import "context"

// Test-only adapter for historical repository fixtures.
// Production redemption continues to use SQLRepository's
// atomic transaction, never this adapter.
var _ atomicReferralRedeemer = (*mockRepository)(nil)

func (m *mockRepository) RedeemReferralAtomically(
	ctx context.Context,
	userID uint,
	codeValue string,
) (*ReferralRedemption, error) {
	code, err := m.GetCodeByCode(ctx, codeValue)
	if err != nil {
		return nil, err
	}

	if err := validateCommercialRedemption(
		userID,
		code,
		true,
		true,
		false,
	); err != nil {
		return nil, err
	}

	redemption := &ReferralRedemption{
		ReferralCodeID: code.ID,
		ReferrerID:     code.UserID,
		ReferredUserID: userID,
		Status:         "pending",
		RewardApplied:  false,
	}

	if err := m.CreateRedemption(
		ctx, redemption,
	); err != nil {
		return nil, err
	}

	if err := m.IncrementCodeUse(
		ctx, code.ID,
	); err != nil {
		return nil, err
	}

	return redemption, nil
}
