package referrals

import (
	"context"
	"database/sql"
	"errors"
	"strings"
)

type CommercialPaymentReversalEvidence struct {
	InvoiceID      string
	CustomerID     string
	SubscriptionID string
	FullyRefunded  bool
	DisputeLost    bool
	StripeVerified bool
}

type CommercialPaymentReversalResult struct {
	PaymentFound         bool
	QualificationRevoked bool
	PointsDelta          int
	DiscountsRevoked     int64
}

func validateCommercialPaymentReversal(
	evidence CommercialPaymentReversalEvidence,
) error {
	if !evidence.StripeVerified ||
		!validCommercialPaymentID(evidence.InvoiceID, "in_") ||
		!validCommercialPaymentID(evidence.CustomerID, "cus_") ||
		!validCommercialPaymentID(evidence.SubscriptionID, "sub_") {
		return ErrInvalidInput
	}

	return nil
}

func commercialPaymentReversalReason(
	fullyRefunded bool,
	disputeLost bool,
) string {
	if disputeLost {
		return "lost_dispute"
	}

	if fullyRefunded {
		return "full_refund"
	}

	return ""
}

func (r *SQLRepository) reverseCommercialPaymentOnce(
	ctx context.Context,
	evidence CommercialPaymentReversalEvidence,
) (CommercialPaymentReversalResult, error) {
	var result CommercialPaymentReversalResult

	if err := validateCommercialPaymentReversal(evidence); err != nil {
		return result, err
	}

	if r == nil || r.db == nil {
		return result, ErrInvalidInput
	}

	reason := commercialPaymentReversalReason(
		evidence.FullyRefunded,
		evidence.DisputeLost,
	)

	if reason == "" {
		return result, nil
	}

	tx, err := r.db.BeginTx(ctx, &sql.TxOptions{
		Isolation: sql.LevelSerializable,
	})

	if err != nil {
		return result, err
	}

	defer tx.Rollback()
	if err := lockCommercialPaymentInvoiceTx(
		ctx, tx, evidence.InvoiceID,
	); err != nil {
		return CommercialPaymentReversalResult{}, err
	}

	// Persist reversal evidence before looking for the payment.
	if err := storeCommercialPaymentReversalTx(
		ctx, tx, evidence,
	); err != nil {
		return CommercialPaymentReversalResult{}, err
	}

	var userID uint
	var customerID, subscriptionID string

	err = tx.QueryRowContext(ctx, `
        SELECT user_id, stripe_customer_id, stripe_subscription_id
        FROM commercial_subscription_payments
        WHERE stripe_invoice_id = $1
    `, evidence.InvoiceID).Scan(
		&userID, &customerID, &subscriptionID,
	)

	if errors.Is(err, sql.ErrNoRows) {
		return result, tx.Commit()
	}

	if err != nil {
		return result, err
	}

	if userID == 0 ||
		strings.TrimSpace(customerID) != evidence.CustomerID ||
		strings.TrimSpace(subscriptionID) != evidence.SubscriptionID {
		return result, ErrInvalidInput
	}

	var redemptionID, referrerID, referredID uint

	err = tx.QueryRowContext(ctx, `
        SELECT redemption_id, referrer_id, referred_user_id
        FROM commercial_referral_qualifications
        WHERE qualifying_invoice_id = $1
    `, evidence.InvoiceID).Scan(
		&redemptionID, &referrerID, &referredID,
	)

	if err != nil && !errors.Is(err, sql.ErrNoRows) {
		return result, err
	}

	if redemptionID != 0 &&
		(referrerID == 0 ||
			referredID != userID ||
			referrerID == userID) {
		return result, ErrInvalidInput
	}

	firstID, secondID := userID, referrerID

	if secondID != 0 && secondID < firstID {
		firstID, secondID = secondID, firstID
	}

	if err := lockCommercialReferralAccount(
		ctx, tx, firstID,
	); err != nil {
		return result, err
	}

	if secondID != 0 && secondID != firstID {
		if err := lockCommercialReferralAccount(
			ctx, tx, secondID,
		); err != nil {
			return result, err
		}
	}

	updated, err := tx.ExecContext(ctx, `
        UPDATE commercial_subscription_payments
        SET fully_refunded = fully_refunded OR $4,
            dispute_lost = dispute_lost OR $5
        WHERE stripe_invoice_id = $1
          AND stripe_customer_id = $2
          AND stripe_subscription_id = $3
          AND user_id = $6
    `,
		evidence.InvoiceID,
		evidence.CustomerID,
		evidence.SubscriptionID,
		evidence.FullyRefunded,
		evidence.DisputeLost,
		userID,
	)

	if err != nil {
		return result, err
	}

	affected, err := updated.RowsAffected()

	if err != nil {
		return result, err
	}

	if affected != 1 {
		return result, ErrInvalidInput
	}

	result.PaymentFound = true

	if redemptionID != 0 {
		updated, err = tx.ExecContext(ctx, `
            UPDATE commercial_referral_qualifications
            SET revoked_at = GREATEST(NOW(), qualified_at),
                revocation_reason = $4
            WHERE redemption_id = $1
              AND qualifying_invoice_id = $2
              AND referrer_id = $3
              AND revoked_at IS NULL
        `,
			redemptionID,
			evidence.InvoiceID,
			referrerID,
			reason,
		)

		if err != nil {
			return CommercialPaymentReversalResult{}, err
		}

		affected, err = updated.RowsAffected()

		if err != nil {
			return CommercialPaymentReversalResult{}, err
		}

		if affected > 1 {
			return CommercialPaymentReversalResult{}, ErrInvalidInput
		}

		if affected == 1 {
			result.QualificationRevoked = true
			result.PointsDelta = -2
		}

		result.DiscountsRevoked, err =
			revokeAvailableCommercialDiscountTx(
				ctx, tx, redemptionID, referrerID,
			)

		if err != nil {
			return CommercialPaymentReversalResult{}, err
		}
	}

	if err := tx.Commit(); err != nil {
		return CommercialPaymentReversalResult{}, err
	}

	return result, nil
}
