package payg

import (
	"context"
	"database/sql"
	"errors"
	"strings"

	"github.com/lib/pq"
)

func (r *SQLRepository) CompletePaymentAtomic(
	ctx context.Context,
	paymentID uint,
	sessionID string,
	paymentIntentID string,
) (*PostingPayment, error) {
	if ctx == nil ||
		paymentID == 0 ||
		strings.TrimSpace(sessionID) == "" ||
		strings.TrimSpace(paymentIntentID) == "" {
		return nil, ErrInvalidInput
	}

	if sessionID != strings.TrimSpace(sessionID) ||
		paymentIntentID != strings.TrimSpace(paymentIntentID) {
		return nil, ErrInvalidInput
	}

	query := `
        UPDATE job_posting_payments
        SET stripe_payment_intent_id = $3,
            status = 'paid',
            updated_at = NOW()
        WHERE id = $1
          AND stripe_checkout_session_id = $2
          AND status = 'pending'
          AND (
              NULLIF(BTRIM(stripe_payment_intent_id), '') IS NULL
              OR stripe_payment_intent_id = $3
          )
        RETURNING
            id,
            job_id,
            user_id,
            job_type,
            amount_pence,
            currency,
            COALESCE(stripe_checkout_session_id, ''),
            COALESCE(stripe_payment_intent_id, ''),
            status,
            created_at,
            updated_at
    `

	payment := &PostingPayment{}

	err := r.db.QueryRowContext(
		ctx,
		query,
		paymentID,
		sessionID,
		paymentIntentID,
	).Scan(
		&payment.ID,
		&payment.JobID,
		&payment.UserID,
		&payment.JobType,
		&payment.AmountPence,
		&payment.Currency,
		&payment.StripeCheckoutSessionID,
		&payment.StripePaymentIntentID,
		&payment.Status,
		&payment.CreatedAt,
		&payment.UpdatedAt,
	)

	if err == nil {
		return payment, nil
	}

	var pqErr *pq.Error

	if errors.As(err, &pqErr) &&
		pqErr.Code == "23505" {
		switch pqErr.Constraint {
		case "uq_payg_payment_intent":
			return nil, ErrInvalidPaymentIntent
		case "uq_payg_active_payment_per_job":
			return nil, ErrDuplicatePayment
		}
	}

	if !errors.Is(err, sql.ErrNoRows) {
		return nil, err
	}

	// No update occurred. Check whether this is an exact
	// successful replay or an invalid payment transition.

	existing, err := r.GetByID(ctx, paymentID)
	if err != nil {
		return nil, err
	}

	if existing == nil ||
		existing.ID != paymentID ||
		existing.StripeCheckoutSessionID != sessionID {
		return nil, ErrInvalidPayment
	}

	if existing.StripePaymentIntentID != "" &&
		existing.StripePaymentIntentID != paymentIntentID {
		return nil, ErrInvalidPaymentIntent
	}

	if existing.Status == PaymentStatusPaid {
		if existing.StripePaymentIntentID != paymentIntentID {
			return nil, ErrInvalidPaymentIntent
		}

		return existing, nil
	}

	if existing.Status != PaymentStatusPending {
		return nil, ErrInvalidStatus
	}

	return nil, ErrInvalidPayment
}
