package payg

import (
	"context"
	"database/sql"
	"errors"
	"strings"
	"time"
)

type SQLRepository struct {
	db *sql.DB
}

func NewSQLRepository(db *sql.DB) *SQLRepository {
	return &SQLRepository{
		db: db,
	}
}

func (r *SQLRepository) Create(ctx context.Context, payment *PostingPayment) error {
	if payment == nil {
		return ErrInvalidPayment
	}

	if payment.JobID == 0 || payment.UserID == 0 {
		return ErrInvalidPayment
	}

	if payment.JobType == "" || payment.AmountPence <= 0 {
		return ErrInvalidPayment
	}

	if payment.Currency == "" {
		payment.Currency = "gbp"
	}

	if payment.Status == "" {
		payment.Status = PaymentStatusPending
	}

	now := time.Now()

	payment.CreatedAt = now
	payment.UpdatedAt = now

	query := `
		INSERT INTO job_posting_payments (
		job_id,
		user_id,
		job_type,
		amount_pence,
		currency,
		stripe_checkout_session_id,
		stripe_payment_intent_id,
		status,
		created_at,
		updated_at
	)
	VALUES (
		$1, $2, $3, $4, $5, $6, $7, $8, $9, $10
	)
	RETURNING id
`

	err := r.db.QueryRowContext(
		ctx,
		query,
		payment.JobID,
		payment.UserID,
		payment.JobType,
		payment.AmountPence,
		payment.Currency,
		nullIfEmpty(payment.StripeCheckoutSessionID),
		nullIfEmpty(payment.StripePaymentIntentID),
		payment.Status,
		payment.CreatedAt,
		payment.UpdatedAt,
	).Scan(&payment.ID)

	if err != nil {
		if strings.Contains(
			err.Error(),
			"job_posting_payments",
		) {
			return err
		}

		return err
	}

	return nil
}

func (r *SQLRepository) GetByID(ctx context.Context, id uint) (*PostingPayment, error) {
	if id == 0 {
		return nil, ErrPaymentNotFound
	}

	query := `
		SELECT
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
		FROM job_posting_payments
		WHERE id = $1
	`

	payment := &PostingPayment{}

	err := r.db.QueryRowContext(
		ctx,
		query,
		id,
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

	if errors.Is(err, sql.ErrNoRows) {
		return nil, ErrPaymentNotFound
	}

	if err != nil {
		return nil, err
	}

	return payment, nil
}

func (r *SQLRepository) GetByJobID(ctx context.Context, jobID uint) (*PostingPayment, error) {
	if jobID == 0 {
		return nil, ErrPaymentNotFound
	}

	query := `
		SELECT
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
		FROM job_posting_payments
		WHERE job_id = $1
		ORDER BY id DESC
		LIMIT 1
	`

	payment := &PostingPayment{}

	err := r.db.QueryRowContext(
		ctx,
		query,
		jobID,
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

	if errors.Is(err, sql.ErrNoRows) {
		return nil, ErrPaymentNotFound
	}

	if err != nil {
		return nil, err
	}

	return payment, nil
}

func (r *SQLRepository) GetByCheckoutSessionID(ctx context.Context, sessionID string) (*PostingPayment, error) {
	sessionID = strings.TrimSpace(sessionID)

	if sessionID == "" {
		return nil, ErrInvalidStripeSession
	}

	query := `
		SELECT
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
		FROM job_posting_payments
		WHERE stripe_checkout_session_id = $1
	`

	payment := &PostingPayment{}

	err := r.db.QueryRowContext(
		ctx,
		query,
		sessionID,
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

	if errors.Is(err, sql.ErrNoRows) {
		return nil, ErrPaymentNotFound
	}

	if err != nil {
		return nil, err
	}

	return payment, nil
}

func (r *SQLRepository) SetStripeCheckoutSession(
	ctx context.Context,
	paymentID uint,
	sessionID string,
) error {
	sessionID = strings.TrimSpace(sessionID)

	if ctx == nil || paymentID == 0 || sessionID == "" {
		return ErrInvalidStripeSession
	}

	query := `
        UPDATE job_posting_payments
        SET stripe_checkout_session_id = $1,
            updated_at = $2
        WHERE id = $3
          AND status = 'pending'
          AND NULLIF(BTRIM(stripe_payment_intent_id), '') IS NULL
          AND (
              NULLIF(BTRIM(stripe_checkout_session_id), '') IS NULL
              OR stripe_checkout_session_id = $1
          )
    `

	result, err := r.db.ExecContext(
		ctx,
		query,
		sessionID,
		time.Now(),
		paymentID,
	)
	if err != nil {
		return err
	}

	rows, err := result.RowsAffected()
	if err != nil {
		return err
	}

	if rows == 1 {
		return nil
	}

	payment, err := r.GetByID(ctx, paymentID)
	if err != nil {
		return err
	}

	if payment.StripeCheckoutSessionID != "" &&
		payment.StripeCheckoutSessionID != sessionID {
		return ErrDuplicatePayment
	}

	if payment.Status != PaymentStatusPending {
		return ErrInvalidStatus
	}

	if payment.StripePaymentIntentID != "" {
		return ErrInvalidPaymentIntent
	}

	return ErrInvalidStripeSession
}

func (r *SQLRepository) SetStripePaymentIntent(ctx context.Context, paymentID uint, paymentIntentID string) error {
	paymentIntentID = strings.TrimSpace(paymentIntentID)

	if paymentID == 0 || paymentIntentID == "" {
		return ErrInvalidPaymentIntent
	}

	query := `
		UPDATE job_posting_payments
		SET
			stripe_payment_intent_id = $1,
			updated_at = $2
		WHERE id = $3
	`

	result, err := r.db.ExecContext(
		ctx,
		query,
		paymentIntentID,
		time.Now(),
		paymentID,
	)
	if err != nil {
		return err
	}

	rows, err := result.RowsAffected()
	if err != nil {
		return err
	}

	if rows == 0 {
		return ErrPaymentNotFound
	}

	return nil
}

func (r *SQLRepository) UpdateStatus(ctx context.Context, paymentID uint, status string) error {
	status = strings.ToLower(strings.TrimSpace(status))

	if paymentID == 0 {
		return ErrPaymentNotFound
	}

	switch status {
	case PaymentStatusPending,
		PaymentStatusPaid,
		PaymentStatusFailed,
		PaymentStatusCancelled,
		PaymentStatusExpired:
	default:
		return ErrInvalidStatus
	}

	query := `
		UPDATE job_posting_payments
		SET
			status = $1,
			updated_at = $2
		WHERE id = $3
	`

	result, err := r.db.ExecContext(
		ctx,
		query,
		status,
		time.Now(),
		paymentID,
	)
	if err != nil {
		return err
	}

	rows, err := result.RowsAffected()
	if err != nil {
		return err
	}

	if rows == 0 {
		return ErrPaymentNotFound
	}

	return nil
}

func nullIfEmpty(value string) interface{} {
	value = strings.TrimSpace(value)

	if value == "" {
		return nil
	}

	return value
}

func (r *SQLRepository) ListByUserID(ctx context.Context, userID uint) ([]PostingPayment, error) {
	query := `
		SELECT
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
		FROM job_posting_payments
		WHERE user_id = $1
		ORDER BY created_at DESC, id DESC
	`

	rows, err := r.db.QueryContext(ctx, query, userID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	payments := []PostingPayment{}

	for rows.Next() {
		var payment PostingPayment

		if err := rows.Scan(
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
		); err != nil {
			return nil, err
		}

		payments = append(payments, payment)
	}

	if err := rows.Err(); err != nil {
		return nil, err
	}

	return payments, nil
}
