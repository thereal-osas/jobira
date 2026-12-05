package referrals

import (
	"context"
	"database/sql"
	"errors"
	"regexp"
	"time"
)

var errCommercialDiscountUnavailable = errors.New(
	"commercial referral discount unavailable",
)

var errCommercialDiscountBinding = errors.New(
	"commercial referral discount binding mismatch",
)

var commercialReservationPattern = regexp.MustCompile(
	`^[A-Za-z0-9_-]{1,200}$`,
)

type commercialDiscountReservation struct {
	RewardID           uint
	RedemptionID       uint
	BeneficiaryUserID  uint
	RewardKind         string
	ReservationKey     string
	DiscountPercentage int
	ReservedAt         time.Time
}

func validateCommercialDiscountReservation(
	userID uint,
	reservationKey string,
) error {
	if userID == 0 ||
		!commercialReservationPattern.MatchString(
			reservationKey,
		) {
		return ErrInvalidInput
	}

	return nil
}

func validCommercialDiscountRewardKind(
	kind string,
) bool {
	return kind == "welcome" || kind == "earned"
}

func scanCommercialDiscountReservation(
	row *sql.Row,
) (*commercialDiscountReservation, error) {
	var result commercialDiscountReservation

	err := row.Scan(
		&result.RewardID,
		&result.RedemptionID,
		&result.BeneficiaryUserID,
		&result.RewardKind,
		&result.ReservationKey,
		&result.DiscountPercentage,
		&result.ReservedAt,
	)

	if err != nil {
		return nil, err
	}

	if result.RewardID == 0 ||
		result.RedemptionID == 0 ||
		result.BeneficiaryUserID == 0 ||
		result.DiscountPercentage != 20 ||
		!validCommercialDiscountRewardKind(
			result.RewardKind,
		) ||
		result.ReservedAt.IsZero() ||
		!commercialReservationPattern.MatchString(
			result.ReservationKey,
		) {
		return nil, errCommercialDiscountBinding
	}

	return &result, nil
}

// Caller must hold the beneficiary account lock and verify
// current programme, account and subscription eligibility.
func reserveCommercialDiscountTx(
	ctx context.Context,
	tx *sql.Tx,
	userID uint,
	reservationKey string,
) (*commercialDiscountReservation, error) {
	if err := validateCommercialDiscountReservation(
		userID, reservationKey,
	); err != nil {
		return nil, err
	}

	existing, err := scanCommercialDiscountReservation(
		tx.QueryRowContext(ctx, `
            SELECT
                id,
                redemption_id,
                beneficiary_user_id,
                reward_kind,
                reservation_key,
                discount_percentage,
                reserved_at
            FROM commercial_referral_discount_rewards
            WHERE beneficiary_user_id = $1
              AND status = 'reserved'
            FOR UPDATE
        `, userID),
	)

	if err == nil {
		if existing.ReservationKey != reservationKey {
			return nil, errCommercialDiscountUnavailable
		}

		return existing, nil
	}

	if !errors.Is(err, sql.ErrNoRows) {
		return nil, err
	}

	result, err := scanCommercialDiscountReservation(
		tx.QueryRowContext(ctx, `
            WITH candidate AS (
                SELECT r.id
                FROM commercial_referral_discount_rewards r
                JOIN users u
                  ON u.id = r.beneficiary_user_id
                WHERE r.beneficiary_user_id = $1
                  AND r.status = 'available'
                  AND u.account_status = 'active'
                  AND u.account_family IN (
                      'solo', 'duo', 'small_team', 'company'
                  )
                  AND (
                      (
                          r.reward_kind = 'welcome'
                          AND NOT EXISTS (
                              SELECT 1
                              FROM commercial_subscription_payments p
                              WHERE p.user_id = $1
                          )
                      )
                      OR
                      (
                          r.reward_kind = 'earned'
                          AND EXISTS (
                              SELECT 1
                              FROM commercial_referral_qualifications q
                              WHERE q.redemption_id = r.redemption_id
                                AND q.referrer_id = $1
                                AND q.programme = 'permanent'
                                AND q.revoked_at IS NULL
                          )
                      )
                  )
                ORDER BY
                    CASE
                        WHEN r.reward_kind = 'welcome' THEN 0
                        ELSE 1
                    END,
                    r.created_at,
                    r.id
                LIMIT 1
                FOR UPDATE OF r
            )
            UPDATE commercial_referral_discount_rewards r
            SET status = 'reserved',
                reservation_key = $2,
                reserved_at = NOW(),
                updated_at = NOW()
            FROM candidate
            WHERE r.id = candidate.id
              AND r.status = 'available'
            RETURNING
                r.id,
                r.redemption_id,
                r.beneficiary_user_id,
                r.reward_kind,
                r.reservation_key,
                r.discount_percentage,
                r.reserved_at
        `, userID, reservationKey),
	)

	if errors.Is(err, sql.ErrNoRows) {
		return nil, ErrCommercialDiscountNotAvailable
	}

	return result, err
}

type commercialDiscountConsumption struct {
	RewardID            uint
	BeneficiaryUserID   uint
	ReservationKey      string
	InvoiceID           string
	BasePricePence      int64
	DiscountAmountPence int64
	AmountPaidPence     int64
	PaidAt              time.Time
}

func validateCommercialDiscountConsumption(
	evidence commercialDiscountConsumption,
	now time.Time,
) error {
	if evidence.RewardID == 0 ||
		validateCommercialDiscountReservation(
			evidence.BeneficiaryUserID,
			evidence.ReservationKey,
		) != nil ||
		!validCommercialPaymentID(
			evidence.InvoiceID, "in_",
		) ||
		evidence.BasePricePence <= 0 ||
		evidence.BasePricePence > 2147483647 ||
		evidence.DiscountAmountPence <= 0 ||
		evidence.AmountPaidPence <= 0 ||
		evidence.PaidAt.IsZero() ||
		now.IsZero() ||
		evidence.PaidAt.After(now) {
		return ErrInvalidInput
	}

	expectedDiscount :=
		(evidence.BasePricePence*20 + 50) / 100

	if evidence.DiscountAmountPence != expectedDiscount ||
		evidence.AmountPaidPence !=
			evidence.BasePricePence-expectedDiscount {
		return errCommercialDiscountBinding
	}

	return nil
}

// Caller must verify the actual Stripe coupon, invoice lines,
// persisted pricing authorization and reservation ownership.
// Amount arithmetic alone is not sufficient payment evidence.
func consumeCommercialDiscountTx(
	ctx context.Context,
	tx *sql.Tx,
	evidence commercialDiscountConsumption,
) error {
	if err := validateCommercialDiscountConsumption(
		evidence, time.Now().UTC(),
	); err != nil {
		return err
	}

	var status string
	var storedInvoiceID string
	var storedReservationKey string

	err := tx.QueryRowContext(ctx, `
        SELECT
            status,
            COALESCE(stripe_invoice_id, ''),
            COALESCE(reservation_key, '')
        FROM commercial_referral_discount_rewards
        WHERE id = $1
          AND beneficiary_user_id = $2
        FOR UPDATE
    `,
		evidence.RewardID,
		evidence.BeneficiaryUserID,
	).Scan(
		&status,
		&storedInvoiceID,
		&storedReservationKey,
	)

	if err != nil {
		return err
	}

	if storedReservationKey != evidence.ReservationKey {
		return errCommercialDiscountBinding
	}

	if status == "consumed" {
		if storedInvoiceID != evidence.InvoiceID {
			return errCommercialDiscountBinding
		}

		return nil
	}

	if status != "reserved" {
		return errCommercialDiscountUnavailable
	}

	updated, err := tx.ExecContext(ctx, `
        UPDATE commercial_referral_discount_rewards r
        SET status = 'consumed',
            stripe_invoice_id = $4,
            consumed_at = NOW(),
            updated_at = NOW()
        WHERE r.id = $1
          AND r.beneficiary_user_id = $2
          AND r.reservation_key = $3
          AND r.status = 'reserved'
          AND r.reserved_at <=
              $6::timestamptz + INTERVAL '1 second'
          AND EXISTS (
              SELECT 1
              FROM commercial_subscription_payments p
              WHERE p.stripe_invoice_id = $4
                AND p.user_id = $2
                AND p.billing_interval = 'monthly'
                AND p.currency = 'gbp'
                AND p.amount_paid_pence = $5
                AND p.paid_at = $6
                AND p.fully_refunded = FALSE
                AND p.dispute_lost = FALSE
          )
          AND (
              r.reward_kind = 'welcome'
              OR EXISTS (
                  SELECT 1
                  FROM commercial_referral_qualifications q
                  WHERE q.redemption_id = r.redemption_id
                    AND q.revoked_at IS NULL
              )
          )
    `,
		evidence.RewardID,
		evidence.BeneficiaryUserID,
		evidence.ReservationKey,
		evidence.InvoiceID,
		evidence.AmountPaidPence,
		evidence.PaidAt.UTC().Truncate(time.Second),
	)

	if err != nil {
		return err
	}

	affected, err := updated.RowsAffected()

	if err != nil {
		return err
	}

	if affected != 1 {
		return errCommercialDiscountBinding
	}

	return nil
}

// Reserved rewards require external payment reconciliation.
// Only unreserved earned rewards can be revoked immediately.
func revokeAvailableCommercialDiscountTx(
	ctx context.Context,
	tx *sql.Tx,
	redemptionID uint,
	referrerID uint,
) (int64, error) {
	if redemptionID == 0 || referrerID == 0 {
		return 0, ErrInvalidInput
	}

	updated, err := tx.ExecContext(ctx, `
        UPDATE commercial_referral_discount_rewards r
        SET status = 'revoked',
            revoked_at = NOW(),
            updated_at = NOW()
        WHERE r.redemption_id = $1
          AND r.beneficiary_user_id = $2
          AND r.reward_kind = 'earned'
          AND r.status = 'available'
          AND EXISTS (
              SELECT 1
              FROM commercial_referral_qualifications q
              WHERE q.redemption_id = $1
                AND q.referrer_id = $2
                AND q.revoked_at IS NOT NULL
          )
    `, redemptionID, referrerID)

	if err != nil {
		return 0, err
	}

	return updated.RowsAffected()
}

// ErrCommercialDiscountNotAvailable identifies an account
// with no eligible discount candidate. Reservation conflicts
// must not be treated as ordinary full-price checkout.
var ErrCommercialDiscountNotAvailable = errors.New(
	"no eligible commercial referral discount available",
)
