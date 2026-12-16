package bookings

import (
	"context"
	"database/sql"
	"errors"
	"github.com/rodrigueghenda/jobira/internal/domain/favorites"
)

func attachDealFlowAgreement(
	ctx context.Context,
	tx *sql.Tx,
	booking *Booking,
	bookingID uint,
) error {
	if booking == nil || bookingID == 0 {
		return ErrInvalidInput
	}

	var negotiationID uint
	var applicationID uint
	var status string
	var linkedBookingID sql.NullInt64

	if err := favorites.AuthorizeTalentPoolBookingInTransaction(
		ctx,
		tx,
		booking.JobID,
		booking.ClientID,
		booking.CleanerID,
		booking.ApplicationID,
	); err != nil {
		switch {
		case errors.Is(err, favorites.ErrInvalidInput):
			return ErrInvalidInput
		case errors.Is(err, favorites.ErrTalentForbidden),
			errors.Is(err, favorites.ErrTalentSubscription),
			errors.Is(err, favorites.ErrCleanerTalentSubscription):
			return ErrForbidden
		default:
			return err
		}
	}

	err := tx.QueryRowContext(ctx, `
        SELECT n.id,
               n.application_id,
               n.status,
               n.booking_id
        FROM dealflow_negotiations n
        JOIN applications a
          ON a.id = n.application_id
        JOIN jobs j
          ON j.id = a.job_id
        WHERE a.job_id = $1
          AND a.cleaner_id = $2
          AND j.client_id = $3
        FOR UPDATE OF n
    `,
		booking.JobID,
		booking.CleanerID,
		booking.ClientID,
	).Scan(
		&negotiationID,
		&applicationID,
		&status,
		&linkedBookingID,
	)

	if errors.Is(err, sql.ErrNoRows) {
		return nil
	}

	if err != nil {
		return err
	}

	if status != "accepted" {
		return ErrBookingConflict
	}

	if linkedBookingID.Valid {
		return ErrBookingExists
	}

	if booking.ApplicationID == nil ||
		*booking.ApplicationID != applicationID {
		return ErrInvalidInput
	}

	applicationResult, err := tx.ExecContext(ctx, `
        UPDATE applications
        SET status = 'accepted',
            updated_at = NOW()
        WHERE id = $1
          AND job_id = $2
          AND cleaner_id = $3
          AND status IN ('pending', 'shortlisted', 'invited')
    `,
		applicationID,
		booking.JobID,
		booking.CleanerID,
	)

	if err != nil {
		return err
	}

	applicationAffected, err := applicationResult.RowsAffected()

	if err != nil {
		return err
	}

	if applicationAffected != 1 {
		return ErrBookingConflict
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
        SELECT
            $1,
            o.amount_pence,
            o.currency,
            o.rate_type,
            o.payment_method,
            1,
            CASE
                WHEN o.proposer_side = 'client'
                THEN o.created_at
                ELSE n.resolved_at
            END,
            CASE
                WHEN o.proposer_side = 'cleaner'
                THEN o.created_at
                ELSE n.resolved_at
            END,
            NOW(),
            NOW()
        FROM dealflow_negotiations n
        JOIN dealflow_offers o
          ON o.negotiation_id = n.id
         AND o.attempt_number = n.accepted_attempt
        WHERE n.id = $2
          AND n.status = 'accepted'
          AND n.booking_id IS NULL
    `, bookingID, negotiationID)

	if err != nil {
		return err
	}

	affected, err := result.RowsAffected()

	if err != nil {
		return err
	}

	if affected != 1 {
		return ErrBookingConflict
	}

	result, err = tx.ExecContext(ctx, `
        UPDATE conversations
        SET booking_id = $1,
            updated_at = NOW()
        WHERE application_id = $2
          AND client_id = $3
          AND cleaner_id = $4
          AND booking_id IS NULL
    `,
		bookingID,
		applicationID,
		booking.ClientID,
		booking.CleanerID,
	)

	if err != nil {
		return err
	}

	affected, err = result.RowsAffected()

	if err != nil {
		return err
	}

	if affected != 1 {
		return ErrBookingConflict
	}

	result, err = tx.ExecContext(ctx, `
        UPDATE dealflow_negotiations
        SET booking_id = $1,
            updated_at = NOW()
        WHERE id = $2
          AND status = 'accepted'
          AND booking_id IS NULL
    `, bookingID, negotiationID)

	if err != nil {
		return err
	}

	affected, err = result.RowsAffected()

	if err != nil {
		return err
	}

	if affected != 1 {
		return ErrBookingConflict
	}

	return nil
}
