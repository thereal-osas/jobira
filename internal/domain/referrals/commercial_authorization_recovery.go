package referrals

import (
	"context"
	"database/sql"
	"time"
)

// Internal billing reconciliation evidence.
// Never populate this structure directly from customer input.
type CommercialAuthorizationRecoveryEvidence struct {
	UserID            uint
	RewardID          uint
	RequestID         string
	CustomerID        string
	CouponID          string
	SessionID         string
	SubscriptionID    string
	InvoiceID         string
	VerifiedAt        time.Time
	StripeVerified    bool
	PaymentImpossible bool
	CouponUnusable    bool
}

func validateCommercialAuthorizationRecovery(
	authorization *CommercialPaymentAuthorization,
	evidence CommercialAuthorizationRecoveryEvidence,
	now time.Time,
) error {
	if authorization == nil ||
		now.IsZero() ||
		evidence.UserID == 0 ||
		evidence.RewardID == 0 ||
		!commercialReservationPattern.MatchString(
			evidence.RequestID,
		) ||
		!evidence.StripeVerified ||
		!evidence.PaymentImpossible ||
		!evidence.CouponUnusable ||
		evidence.VerifiedAt.IsZero() ||
		evidence.VerifiedAt.After(now) ||
		evidence.VerifiedAt.Before(now.Add(-5*time.Minute)) ||
		authorization.AuthorizedAt.IsZero() ||
		!authorization.ExpiresAt.After(
			authorization.AuthorizedAt,
		) ||
		authorization.ExpiresAt.After(now) ||
		evidence.VerifiedAt.Before(
			authorization.ExpiresAt,
		) {
		return errCommercialAuthorizationInvalid
	}

	if authorization.UserID != evidence.UserID ||
		authorization.RewardID != evidence.RewardID ||
		authorization.RequestID != evidence.RequestID ||
		authorization.CustomerID != evidence.CustomerID ||
		authorization.CouponID != evidence.CouponID ||
		authorization.SessionID != evidence.SessionID ||
		authorization.SubscriptionID != evidence.SubscriptionID ||
		authorization.InvoiceID != evidence.InvoiceID ||
		!validCommercialPaymentID(
			evidence.CustomerID, "cus_",
		) {
		return errCommercialAuthorizationInvalid
	}

	switch authorization.Status {
	case "reserved", "coupon_created", "submitted", "expired":
	default:
		return errCommercialAuthorizationInvalid
	}

	switch authorization.Kind {
	case "checkout":
		if authorization.SubscriptionID != "" ||
			authorization.InvoiceID != "" {
			return errCommercialAuthorizationInvalid
		}

		if authorization.Status == "submitted" &&
			!validCommercialPaymentID(
				authorization.SessionID, "cs_",
			) {
			return errCommercialAuthorizationInvalid
		}

	case "renewal":
		if authorization.SessionID != "" ||
			!validCommercialPaymentID(
				authorization.SubscriptionID, "sub_",
			) ||
			!validCommercialPaymentID(
				authorization.InvoiceID, "in_",
			) {
			return errCommercialAuthorizationInvalid
		}

	default:
		return errCommercialAuthorizationInvalid
	}

	return nil
}

const commercialAuthorizationExpire = `
UPDATE commercial_referral_payment_authorizations
SET status = 'expired',
    updated_at = NOW()
WHERE request_id = $1
  AND user_id = $2
  AND reward_id = $3
  AND status IN (
      'reserved','coupon_created','submitted'
  )
  AND authorization_expires_at <= clock_timestamp()
`

const commercialAuthorizationRecoveryReward = `
UPDATE commercial_referral_discount_rewards r
SET status = CASE
        WHEN r.reward_kind = 'earned'
         AND NOT EXISTS (
             SELECT 1
             FROM commercial_referral_qualifications q
             WHERE q.redemption_id = r.redemption_id
               AND q.referrer_id = r.beneficiary_user_id
               AND q.programme = 'permanent'
               AND q.revoked_at IS NULL
         )
        THEN 'revoked'
        WHEN r.reward_kind = 'welcome'
         AND EXISTS (
             SELECT 1
             FROM commercial_subscription_payments p
             WHERE p.user_id = r.beneficiary_user_id
         )
        THEN 'revoked'
        ELSE 'available'
    END,
    reservation_key = CASE
        WHEN r.reward_kind = 'earned'
         AND NOT EXISTS (
             SELECT 1
             FROM commercial_referral_qualifications q
             WHERE q.redemption_id = r.redemption_id
               AND q.referrer_id = r.beneficiary_user_id
               AND q.programme = 'permanent'
               AND q.revoked_at IS NULL
         )
        THEN r.reservation_key
        WHEN r.reward_kind = 'welcome'
         AND EXISTS (
             SELECT 1
             FROM commercial_subscription_payments p
             WHERE p.user_id = r.beneficiary_user_id
         )
        THEN r.reservation_key
        ELSE NULL
    END,
    reserved_at = CASE
        WHEN r.reward_kind = 'earned'
         AND NOT EXISTS (
             SELECT 1
             FROM commercial_referral_qualifications q
             WHERE q.redemption_id = r.redemption_id
               AND q.referrer_id = r.beneficiary_user_id
               AND q.programme = 'permanent'
               AND q.revoked_at IS NULL
         )
        THEN r.reserved_at
        WHEN r.reward_kind = 'welcome'
         AND EXISTS (
             SELECT 1
             FROM commercial_subscription_payments p
             WHERE p.user_id = r.beneficiary_user_id
         )
        THEN r.reserved_at
        ELSE NULL
    END,
    revoked_at = CASE
        WHEN r.reward_kind = 'earned'
         AND NOT EXISTS (
             SELECT 1
             FROM commercial_referral_qualifications q
             WHERE q.redemption_id = r.redemption_id
               AND q.referrer_id = r.beneficiary_user_id
               AND q.programme = 'permanent'
               AND q.revoked_at IS NULL
         )
        THEN NOW()
        WHEN r.reward_kind = 'welcome'
         AND EXISTS (
             SELECT 1
             FROM commercial_subscription_payments p
             WHERE p.user_id = r.beneficiary_user_id
         )
        THEN NOW()
        ELSE NULL
    END,
    updated_at = NOW()
WHERE r.id = $1
  AND r.beneficiary_user_id = $2
  AND r.reservation_key = $3
  AND r.status = 'reserved'
  AND r.stripe_invoice_id IS NULL
  AND EXISTS (
      SELECT 1
      FROM commercial_referral_payment_authorizations a
      WHERE a.request_id = $3
        AND a.reward_id = r.id
        AND a.user_id = r.beneficiary_user_id
        AND a.status = 'expired'
  )
RETURNING r.status
`

func (r *SQLRepository) RecoverCommercialPaymentAuthorization(
	ctx context.Context,
	evidence CommercialAuthorizationRecoveryEvidence,
) error {
	if evidence.UserID == 0 ||
		evidence.RewardID == 0 ||
		!commercialReservationPattern.MatchString(
			evidence.RequestID,
		) ||
		!evidence.StripeVerified ||
		!evidence.PaymentImpossible ||
		!evidence.CouponUnusable {
		return errCommercialAuthorizationInvalid
	}

	tx, err := r.db.BeginTx(
		ctx,
		&sql.TxOptions{
			Isolation: sql.LevelSerializable,
		},
	)

	if err != nil {
		return err
	}

	defer tx.Rollback()

	if err := lockCommercialReferralAccount(
		ctx, tx, evidence.UserID,
	); err != nil {
		return err
	}

	authorization, err := readCommercialAuthorizationTx(
		ctx, tx, evidence.RequestID,
	)

	if err != nil {
		return err
	}

	if err := validateCommercialAuthorizationRecovery(
		authorization, evidence, time.Now().UTC(),
	); err != nil {
		return err
	}

	// An already completed recovery must never touch
	// a reward that may now have a newer reservation.
	if authorization.Status == "expired" {
		return tx.Commit()
	}

	result, err := tx.ExecContext(
		ctx,
		commercialAuthorizationExpire,
		evidence.RequestID,
		evidence.UserID,
		evidence.RewardID,
	)

	if err != nil {
		return err
	}

	if err := requireCommercialAuthorizationUpdate(
		result,
	); err != nil {
		return err
	}

	var rewardStatus string

	err = tx.QueryRowContext(
		ctx,
		commercialAuthorizationRecoveryReward,
		evidence.RewardID,
		evidence.UserID,
		evidence.RequestID,
	).Scan(&rewardStatus)

	if err != nil {
		return err
	}

	if rewardStatus != "available" &&
		rewardStatus != "revoked" {
		return errCommercialAuthorizationInvalid
	}

	return tx.Commit()
}
