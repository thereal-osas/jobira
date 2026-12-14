package bookings

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
)

func loadRecurringDealFlowAgreement(
	ctx context.Context,
	tx *sql.Tx,
	params CreateRecurringSeriesParams,
) (*UpsertRateAgreementRequest, error) {
	var negotiationID uint
	var applicationID uint
	var status string
	var linkedBookingID sql.NullInt64

	err := tx.QueryRowContext(ctx, `
        SELECT n.id, n.application_id,
               n.status, n.booking_id
        FROM dealflow_negotiations n
        JOIN applications a ON a.id = n.application_id
        JOIN jobs j ON j.id = a.job_id
        WHERE a.job_id = $1
          AND a.cleaner_id = $2
          AND j.client_id = $3
        FOR UPDATE OF n
    `, params.JobID, params.CleanerID, params.ClientID).
		Scan(
			&negotiationID,
			&applicationID,
			&status,
			&linkedBookingID,
		)

	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil
	}

	if err != nil {
		return nil, fmt.Errorf("load recurring negotiation: %w", err)
	}

	if status != "accepted" {
		return nil, ErrBookingConflict
	}

	if params.ApplicationID == nil ||
		*params.ApplicationID != applicationID {
		return nil, ErrInvalidInput
	}

	// Preserve the original single-booking contractual handover.
	// Recurring occurrences must not consume or replace it.
	if linkedBookingID.Valid {
		return nil, ErrBookingExists
	}

	agreement := &UpsertRateAgreementRequest{}

	err = tx.QueryRowContext(ctx, `
        SELECT o.amount_pence, o.currency,
               o.rate_type, o.payment_method
        FROM dealflow_negotiations n
        JOIN dealflow_offers o
          ON o.negotiation_id = n.id
         AND o.attempt_number = n.accepted_attempt
        WHERE n.id = $1
          AND n.status = 'accepted'
          AND n.booking_id IS NULL
        FOR SHARE OF o
    `, negotiationID).Scan(
		&agreement.AmountPence,
		&agreement.Currency,
		&agreement.RateType,
		&agreement.PaymentMethod,
	)

	if errors.Is(err, sql.ErrNoRows) {
		return nil, ErrBookingConflict
	}

	if err != nil {
		return nil, fmt.Errorf("load accepted recurring terms: %w", err)
	}

	if err := agreement.NormalizeAndValidate(); err != nil {
		return nil, err
	}

	return agreement, nil
}

func persistRecurringDealFlowAgreement(
	ctx context.Context,
	tx *sql.Tx,
	bookingID uint,
	agreement *UpsertRateAgreementRequest,
) error {
	if agreement == nil {
		return nil
	}

	if bookingID == 0 {
		return ErrInvalidInput
	}

	terms := *agreement

	if err := terms.NormalizeAndValidate(); err != nil {
		return err
	}

	result, err := tx.ExecContext(ctx, `
        INSERT INTO booking_rate_agreements (
            booking_id,
            amount_pence,
            currency,
            rate_type,
            payment_method,
            version,
            client_approved_at,
            cleaner_approved_at,
            created_at,
            updated_at
        )
        VALUES ($1, $2, $3, $4, $5, 1, NULL, NULL, NOW(), NOW())
    `, bookingID,
		terms.AmountPence,
		terms.Currency,
		terms.RateType,
		terms.PaymentMethod,
	)

	if err != nil {
		return fmt.Errorf("persist recurring agreement: %w", err)
	}

	affected, err := result.RowsAffected()
	if err != nil {
		return err
	}

	if affected != 1 {
		return ErrBookingConflict
	}

	return nil
}

func attachInitialRecurringDealFlow(
	ctx context.Context,
	tx *sql.Tx,
	params CreateRecurringSeriesParams,
	bookingID uint,
) (bool, error) {
	var linkedBookingID sql.NullInt64

	err := tx.QueryRowContext(ctx, `
        SELECT n.booking_id
        FROM dealflow_negotiations n
        JOIN applications a ON a.id = n.application_id
        JOIN jobs j ON j.id = a.job_id
        WHERE a.job_id = $1
          AND a.cleaner_id = $2
          AND j.client_id = $3
          AND n.status = 'accepted'
        FOR UPDATE OF n
    `, params.JobID, params.CleanerID,
		params.ClientID).Scan(&linkedBookingID)

	if errors.Is(err, sql.ErrNoRows) {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	if linkedBookingID.Valid {
		return false, nil
	}

	booking := &Booking{
		JobID:         params.JobID,
		ApplicationID: params.ApplicationID,
		ClientID:      params.ClientID,
		CleanerID:     params.CleanerID,
		Status:        "pending",
	}

	if err := attachDealFlowAgreement(
		ctx, tx, booking, bookingID,
	); err != nil {
		return false, err
	}

	result, err := tx.ExecContext(ctx, `
        UPDATE booking_rate_agreements
        SET client_approved_at = NULL,
            cleaner_approved_at = NULL,
            updated_at = NOW()
        WHERE booking_id = $1
    `, bookingID)

	if err != nil {
		return false, err
	}

	affected, err := result.RowsAffected()
	if err != nil {
		return false, err
	}
	if affected != 1 {
		return false, ErrBookingConflict
	}

	return true, nil
}
