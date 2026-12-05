package referrals

import (
	"context"
	"database/sql"
	"time"
)

type commercialWelcomeEligibility struct {
	UserID                   uint
	LaunchStart              time.Time
	Now                      time.Time
	AccountFamily            string
	BillingInterval          string
	Tier                     string
	AccountActive            bool
	PlanAvailable            bool
	PaymentHistoryVerified   bool
	PreviousPaidSubscription bool
}

func commercialWelcomeEligible(
	input commercialWelcomeEligibility,
) bool {
	return input.UserID != 0 &&
		input.AccountActive &&
		input.PlanAvailable &&
		input.PaymentHistoryVerified &&
		!input.PreviousPaidSubscription &&
		commercialCleaningFamily(input.AccountFamily) &&
		input.BillingInterval == "monthly" &&
		(input.Tier == "standard" ||
			input.Tier == "premium") &&
		permanentReferralProgrammeActive(
			false,
			input.LaunchStart,
			input.Now,
		)
}

// Caller must hold the beneficiary account lock and verify
// Stripe payment history and current catalogue eligibility.
// This operation does not authorize or consume a Stripe coupon.
func issueCommercialWelcomeDiscountTx(
	ctx context.Context,
	tx *sql.Tx,
	input commercialWelcomeEligibility,
) (bool, error) {
	if !commercialWelcomeEligible(input) {
		return false, nil
	}

	result, err := tx.ExecContext(ctx, `
        INSERT INTO commercial_referral_discount_rewards (
            redemption_id,
            beneficiary_user_id,
            reward_kind,
            discount_percentage
        )
        SELECT
            rr.id,
            rr.referred_user_id,
            'welcome',
            20
        FROM referral_redemptions rr
        JOIN users referred
          ON referred.id = rr.referred_user_id
        JOIN users referrer
          ON referrer.id = rr.referrer_id
        WHERE rr.referred_user_id = $1
          AND rr.referrer_id <> rr.referred_user_id
          AND rr.status = 'pending'
          AND rr.reward_applied = FALSE
          AND referred.account_status = 'active'
          AND referrer.account_status = 'active'
          AND referred.account_family = $2
          AND referred.account_family IN (
              'solo', 'duo', 'small_team', 'company'
          )
          AND referrer.account_family IN (
              'solo', 'duo', 'small_team', 'company'
          )
          AND NOT EXISTS (
              SELECT 1
              FROM commercial_subscription_payments p
              WHERE p.user_id = rr.referred_user_id
          )
          AND NOT EXISTS (
              SELECT 1
              FROM commercial_referral_qualifications q
              WHERE q.referred_user_id = rr.referred_user_id
          )
        ON CONFLICT DO NOTHING
    `,
		input.UserID,
		input.AccountFamily,
	)

	if err != nil {
		return false, err
	}

	affected, err := result.RowsAffected()

	if err != nil {
		return false, err
	}

	if affected > 1 {
		return false, errCommercialReferralNotEligible
	}

	return affected == 1, nil
}
