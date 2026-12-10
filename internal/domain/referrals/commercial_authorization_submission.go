package referrals

import (
	"context"
	"database/sql"
	"regexp"
	"time"
)

var commercialCouponPattern = regexp.MustCompile(`^[A-Za-z0-9_-]{1,255}$`)

type CommercialAuthorizationSubmission struct {
	UserID         uint
	RequestID      string
	CouponID       string
	SessionID      string
	SubscriptionID string
	InvoiceID      string
}

func validateCommercialCouponBinding(
	userID uint,
	requestID string,
	couponID string,
) error {
	if userID == 0 ||
		!commercialReservationPattern.MatchString(requestID) ||
		!commercialCouponPattern.MatchString(couponID) {
		return errCommercialAuthorizationInvalid
	}

	return nil
}

func validateCommercialSubmission(
	authorization *CommercialPaymentAuthorization,
	submission CommercialAuthorizationSubmission,
	now time.Time,
) error {
	if err := validateCommercialCouponBinding(
		submission.UserID,
		submission.RequestID,
		submission.CouponID,
	); err != nil {
		return err
	}

	if authorization == nil ||
		now.IsZero() ||
		authorization.RewardID == 0 ||
		authorization.UserID != submission.UserID ||
		authorization.RequestID != submission.RequestID ||
		authorization.CouponID != submission.CouponID ||
		!authorization.ExpiresAt.After(now) ||
		(authorization.Status != "coupon_created" &&
			authorization.Status != "submitted") {
		return errCommercialAuthorizationInvalid
	}

	switch authorization.Kind {
	case "checkout":
		if !validCommercialPaymentID(
			submission.SessionID, "cs_",
		) ||
			submission.SubscriptionID != "" ||
			submission.InvoiceID != "" {
			return errCommercialAuthorizationInvalid
		}

		if authorization.Status == "submitted" &&
			authorization.SessionID != submission.SessionID {
			return errCommercialAuthorizationInvalid
		}

	case "renewal":
		if submission.SessionID != "" ||
			!validCommercialPaymentID(
				submission.SubscriptionID, "sub_",
			) ||
			!validCommercialPaymentID(
				submission.InvoiceID, "in_",
			) ||
			authorization.SubscriptionID != submission.SubscriptionID ||
			authorization.InvoiceID != submission.InvoiceID {
			return errCommercialAuthorizationInvalid
		}

	default:
		return errCommercialAuthorizationInvalid
	}

	return nil
}

const commercialAuthorizationRewardCheck = `
SELECT EXISTS (
    SELECT 1
    FROM commercial_referral_discount_rewards r
    JOIN users u
      ON u.id = r.beneficiary_user_id
    WHERE r.id = $1
      AND r.beneficiary_user_id = $2
      AND r.reservation_key = $3
      AND r.status = 'reserved'
      AND r.discount_percentage = 20
      AND u.account_status = 'active'
      AND u.account_family IN (
          'solo','duo','small_team','company'
      )
      AND (
          (
              r.reward_kind = 'welcome'
              AND NOT EXISTS (
                  SELECT 1
                  FROM commercial_subscription_payments p
                  WHERE p.user_id = r.beneficiary_user_id
              )
          )
          OR
          (
              r.reward_kind = 'earned'
              AND EXISTS (
                  SELECT 1
                  FROM commercial_referral_qualifications q
                  WHERE q.redemption_id = r.redemption_id
                    AND q.referrer_id = r.beneficiary_user_id
                    AND q.programme = 'permanent'
                    AND q.revoked_at IS NULL
              )
          )
      )
)
`

func checkCommercialAuthorizationRewardTx(
	ctx context.Context,
	tx *sql.Tx,
	authorization *CommercialPaymentAuthorization,
) error {
	var eligible bool

	err := tx.QueryRowContext(
		ctx,
		commercialAuthorizationRewardCheck,
		authorization.RewardID,
		authorization.UserID,
		authorization.RequestID,
	).Scan(&eligible)

	if err != nil {
		return err
	}

	if !eligible {
		return errCommercialAuthorizationInvalid
	}

	return nil
}

const commercialAuthorizationBindCoupon = `
UPDATE commercial_referral_payment_authorizations
SET stripe_coupon_id = $3,
    status = 'coupon_created'
WHERE request_id = $1
  AND user_id = $2
  AND status = 'reserved'
  AND stripe_coupon_id IS NULL
  AND authorization_expires_at > clock_timestamp()
`

const commercialAuthorizationSubmit = `
UPDATE commercial_referral_payment_authorizations
SET stripe_session_id = NULLIF($4,''),
    status = 'submitted'
WHERE request_id = $1
  AND user_id = $2
  AND stripe_coupon_id = $3
  AND status = 'coupon_created'
  AND authorization_expires_at > clock_timestamp()
  AND (
      (
          authorization_kind = 'checkout'
          AND $4 <> ''
          AND $5 = ''
          AND $6 = ''
      )
      OR
      (
          authorization_kind = 'renewal'
          AND $4 = ''
          AND stripe_subscription_id = $5
          AND stripe_invoice_id = $6
      )
  )
`

func requireCommercialAuthorizationUpdate(
	result sql.Result,
) error {
	affected, err := result.RowsAffected()

	if err != nil {
		return err
	}

	if affected != 1 {
		return errCommercialAuthorizationInvalid
	}

	return nil
}

// The internal billing caller must verify the Stripe coupon
// against the stored product, currency, amount and expiry.
func (r *SQLRepository) BindCommercialAuthorizationCoupon(
	ctx context.Context,
	userID uint,
	requestID string,
	couponID string,
) error {
	if err := validateCommercialCouponBinding(
		userID, requestID, couponID,
	); err != nil {
		return err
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
		ctx, tx, userID,
	); err != nil {
		return err
	}

	authorization, err := readCommercialAuthorizationTx(
		ctx, tx, requestID,
	)

	if err != nil {
		return err
	}

	if authorization.UserID != userID ||
		!authorization.ExpiresAt.After(time.Now().UTC()) {
		return errCommercialAuthorizationInvalid
	}

	if err := checkCommercialAuthorizationRewardTx(
		ctx, tx, authorization,
	); err != nil {
		return err
	}

	if authorization.Status == "coupon_created" ||
		authorization.Status == "submitted" {
		if authorization.CouponID != couponID {
			return errCommercialAuthorizationInvalid
		}

		return tx.Commit()
	}

	if authorization.Status != "reserved" ||
		authorization.CouponID != "" {
		return errCommercialAuthorizationInvalid
	}

	result, err := tx.ExecContext(
		ctx,
		commercialAuthorizationBindCoupon,
		requestID,
		userID,
		couponID,
	)

	if err != nil {
		return err
	}

	if err := requireCommercialAuthorizationUpdate(
		result,
	); err != nil {
		return err
	}

	return tx.Commit()
}

// The billing caller must independently verify the
// Stripe checkout session or held renewal invoice.
func (r *SQLRepository) SubmitCommercialPaymentAuthorization(
	ctx context.Context,
	submission CommercialAuthorizationSubmission,
) error {
	if err := validateCommercialCouponBinding(
		submission.UserID,
		submission.RequestID,
		submission.CouponID,
	); err != nil {
		return err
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
		ctx, tx, submission.UserID,
	); err != nil {
		return err
	}

	authorization, err := readCommercialAuthorizationTx(
		ctx, tx, submission.RequestID,
	)

	if err != nil {
		return err
	}

	if err := validateCommercialSubmission(
		authorization,
		submission,
		time.Now().UTC(),
	); err != nil {
		return err
	}

	if err := checkCommercialAuthorizationRewardTx(
		ctx, tx, authorization,
	); err != nil {
		return err
	}

	if authorization.Status == "submitted" {
		return tx.Commit()
	}

	result, err := tx.ExecContext(
		ctx,
		commercialAuthorizationSubmit,
		submission.RequestID,
		submission.UserID,
		submission.CouponID,
		submission.SessionID,
		submission.SubscriptionID,
		submission.InvoiceID,
	)

	if err != nil {
		return err
	}

	if err := requireCommercialAuthorizationUpdate(
		result,
	); err != nil {
		return err
	}

	return tx.Commit()
}
