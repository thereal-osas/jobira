package referrals

import (
	"context"
	"database/sql"
	"errors"
	"strings"
)

type atomicReferralRedeemer interface {
	RedeemReferralAtomically(
		context.Context,
		uint,
		string,
	) (*ReferralRedemption, error)
}

var _ atomicReferralRedeemer = (*SQLRepository)(nil)

func validateCommercialRedemption(
	userID uint,
	code *ReferralCode,
	referredActive bool,
	referrerActive bool,
	alreadyRedeemed bool,
) error {
	if userID == 0 {
		return ErrInvalidInput
	}

	if code == nil {
		return ErrReferralNotFound
	}

	if code.ID == 0 ||
		code.UserID == 0 ||
		code.MaxUses < 0 ||
		code.TimesUsed < 0 {
		return ErrInvalidInput
	}

	if !code.IsActive ||
		!referredActive ||
		!referrerActive {
		return ErrReferralInactive
	}

	if code.UserID == userID {
		return ErrCannotReferSelf
	}

	if alreadyRedeemed {
		return ErrAlreadyRedeemed
	}

	if code.MaxUses > 0 &&
		code.TimesUsed >= code.MaxUses {
		return ErrReferralLimitReached
	}

	return nil
}

func (r *SQLRepository) RedeemReferralAtomically(
	ctx context.Context,
	userID uint,
	rawCode string,
) (*ReferralRedemption, error) {
	codeValue := strings.ToLower(
		strings.TrimSpace(rawCode),
	)

	if userID == 0 || codeValue == "" {
		return nil, ErrInvalidInput
	}

	tx, err := r.db.BeginTx(ctx, nil)
	if err != nil {
		return nil, err
	}
	defer tx.Rollback()

	// Serialize all referral redemptions for this user,
	// including attempts using different referral codes.
	var accountStatus string

	err = tx.QueryRowContext(ctx, `
        SELECT account_status
        FROM users
        WHERE id = $1
        FOR UPDATE
    `, userID).Scan(&accountStatus)

	if errors.Is(err, sql.ErrNoRows) {
		return nil, ErrInvalidInput
	}

	if err != nil {
		return nil, err
	}

	if accountStatus != "active" {
		return nil, ErrReferralInactive
	}

	var code ReferralCode

	// Serialize usage of the same referral code.
	err = tx.QueryRowContext(ctx, `
        SELECT
            id,
            user_id,
            is_active,
            max_uses,
            times_used
        FROM referral_codes
        WHERE code = $1
        FOR UPDATE
    `, codeValue).Scan(
		&code.ID,
		&code.UserID,
		&code.IsActive,
		&code.MaxUses,
		&code.TimesUsed,
	)

	if errors.Is(err, sql.ErrNoRows) {
		return nil, ErrReferralNotFound
	}

	if err != nil {
		return nil, err
	}

	if code.UserID == userID {
		return nil, ErrCannotReferSelf
	}

	var referrerActive bool

	err = tx.QueryRowContext(ctx, `
        SELECT EXISTS (
            SELECT 1
            FROM users
            WHERE id = $1
              AND account_status = 'active'
        )
    `, code.UserID).Scan(&referrerActive)

	if err != nil {
		return nil, err
	}

	var alreadyRedeemed bool

	err = tx.QueryRowContext(ctx, `
        SELECT EXISTS (
            SELECT 1
            FROM referral_redemptions
            WHERE referred_user_id = $1
        )
    `, userID).Scan(&alreadyRedeemed)

	if err != nil {
		return nil, err
	}

	if err := validateCommercialRedemption(
		userID,
		&code,
		true,
		referrerActive,
		alreadyRedeemed,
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

	err = tx.QueryRowContext(ctx, `
        INSERT INTO referral_redemptions (
            referral_code_id,
            referrer_id,
            referred_user_id,
            status,
            reward_applied,
            created_at,
            updated_at
        )
        VALUES (
            $1, $2, $3,
            'pending', false,
            NOW(), NOW()
        )
        RETURNING id, created_at, updated_at
    `,
		redemption.ReferralCodeID,
		redemption.ReferrerID,
		redemption.ReferredUserID,
	).Scan(
		&redemption.ID,
		&redemption.CreatedAt,
		&redemption.UpdatedAt,
	)

	if err != nil {
		if strings.Contains(
			strings.ToLower(err.Error()),
			"duplicate key",
		) {
			return nil, ErrAlreadyRedeemed
		}

		return nil, err
	}

	result, err := tx.ExecContext(ctx, `
        UPDATE referral_codes
        SET times_used = times_used + 1,
            updated_at = NOW()
        WHERE id = $1
          AND user_id = $2
          AND is_active = true
          AND (
              max_uses = 0
              OR times_used < max_uses
          )
    `, code.ID, code.UserID)

	if err != nil {
		return nil, err
	}

	affected, err := result.RowsAffected()
	if err != nil {
		return nil, err
	}

	if affected != 1 {
		return nil, ErrReferralLimitReached
	}

	if err := tx.Commit(); err != nil {
		return nil, err
	}

	return redemption, nil
}
