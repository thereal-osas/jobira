package bookings

import (
	"context"
	"database/sql"
	"errors"
)

func (r *SQLRateAgreementRepository) GetByBookingID(
	ctx context.Context,
	bookingID uint,
) (*RateAgreement, error) {
	if bookingID == 0 {
		return nil, ErrInvalidRateAgreement
	}

	query := `
        SELECT
            id,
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
        FROM booking_rate_agreements
        WHERE booking_id = $1
    `

	agreement := &RateAgreement{}

	err := r.db.QueryRowContext(ctx, query, bookingID).Scan(
		&agreement.ID,
		&agreement.BookingID,
		&agreement.AmountPence,
		&agreement.Currency,
		&agreement.RateType,
		&agreement.PaymentMethod,
		&agreement.Version,
		&agreement.ClientApprovedAt,
		&agreement.CleanerApprovedAt,
		&agreement.CreatedAt,
		&agreement.UpdatedAt,
	)

	if errors.Is(err, sql.ErrNoRows) {
		return nil, ErrRateAgreementNotFound
	}

	if err != nil {
		return nil, err
	}

	return agreement, nil
}

func (r *SQLRateAgreementRepository) Upsert(
	ctx context.Context,
	bookingID uint,
	userID uint,
	expectedVersion int,
	req UpsertRateAgreementRequest,
) (*RateAgreement, error) {
	if bookingID == 0 || userID == 0 || expectedVersion < 0 {
		return nil, ErrInvalidRateAgreement
	}

	if err := req.NormalizeAndValidate(); err != nil {
		return nil, err
	}

	tx, err := r.db.BeginTx(ctx, nil)
	if err != nil {
		return nil, err
	}
	defer tx.Rollback()

	var status string
	var clientID, cleanerID uint

	err = tx.QueryRowContext(ctx, `
        SELECT status, client_id, cleaner_id
        FROM bookings
        WHERE id = $1
        FOR UPDATE
    `, bookingID).Scan(&status, &clientID, &cleanerID)

	if errors.Is(err, sql.ErrNoRows) {
		return nil, ErrRateAgreementNotFound
	}
	if err != nil {
		return nil, err
	}

	if status != "pending" {
		return nil, ErrRateAgreementConflict
	}

	if userID != clientID && userID != cleanerID {
		return nil, ErrRateAgreementConflict
	}

	if clientID == cleanerID {
		return nil, ErrRateAgreementConflict
	}

	agreement := &RateAgreement{}

	err = tx.QueryRowContext(ctx, `
        SELECT
            id, booking_id, amount_pence, currency,
            rate_type, payment_method, version,
            client_approved_at, cleaner_approved_at,
            created_at, updated_at
        FROM booking_rate_agreements
        WHERE booking_id = $1
        FOR UPDATE
    `, bookingID).Scan(
		&agreement.ID,
		&agreement.BookingID,
		&agreement.AmountPence,
		&agreement.Currency,
		&agreement.RateType,
		&agreement.PaymentMethod,
		&agreement.Version,
		&agreement.ClientApprovedAt,
		&agreement.CleanerApprovedAt,
		&agreement.CreatedAt,
		&agreement.UpdatedAt,
	)

	if errors.Is(err, sql.ErrNoRows) {
		if expectedVersion != 0 {
			return nil, ErrRateAgreementConflict
		}

		err = tx.QueryRowContext(ctx, `
            INSERT INTO booking_rate_agreements (
                booking_id, amount_pence, currency,
                rate_type, payment_method
            )
            VALUES ($1, $2, $3, $4, $5)
            RETURNING
                id, booking_id, amount_pence, currency,
                rate_type, payment_method, version,
                client_approved_at, cleaner_approved_at,
                created_at, updated_at
        `,
			bookingID,
			req.AmountPence,
			req.Currency,
			req.RateType,
			req.PaymentMethod,
		).Scan(
			&agreement.ID,
			&agreement.BookingID,
			&agreement.AmountPence,
			&agreement.Currency,
			&agreement.RateType,
			&agreement.PaymentMethod,
			&agreement.Version,
			&agreement.ClientApprovedAt,
			&agreement.CleanerApprovedAt,
			&agreement.CreatedAt,
			&agreement.UpdatedAt,
		)
	} else if err == nil {
		if agreement.Version != expectedVersion {
			return nil, ErrRateAgreementConflict
		}

		unchanged :=
			agreement.AmountPence == req.AmountPence &&
				agreement.Currency == req.Currency &&
				agreement.RateType == req.RateType &&
				agreement.PaymentMethod == req.PaymentMethod

		if !unchanged {
			var dealFlowLocked bool

			err = tx.QueryRowContext(ctx, `
                SELECT EXISTS (
                    SELECT 1
                    FROM dealflow_negotiations n
JOIN bookings original_booking
  ON original_booking.id = n.booking_id
JOIN bookings target_booking
  ON target_booking.id = $1
WHERE n.status = 'accepted'
  AND (
      n.booking_id = target_booking.id
      OR (
          original_booking.recurring_series_id IS NOT NULL
          AND original_booking.recurring_series_id =
              target_booking.recurring_series_id
      )
  )
                )
            `, bookingID).Scan(&dealFlowLocked)

			if err != nil {
				return nil, err
			}

			if dealFlowLocked {
				return nil, ErrRateAgreementConflict
			}

			err = tx.QueryRowContext(ctx, `
                UPDATE booking_rate_agreements
                SET amount_pence = $2,
                    currency = $3,
                    rate_type = $4,
                    payment_method = $5,
                    version = version + 1,
                    client_approved_at = NULL,
                    cleaner_approved_at = NULL,
                    updated_at = NOW()
                WHERE booking_id = $1
                RETURNING
                    id, booking_id, amount_pence, currency,
                    rate_type, payment_method, version,
                    client_approved_at, cleaner_approved_at,
                    created_at, updated_at
            `,
				bookingID,
				req.AmountPence,
				req.Currency,
				req.RateType,
				req.PaymentMethod,
			).Scan(
				&agreement.ID,
				&agreement.BookingID,
				&agreement.AmountPence,
				&agreement.Currency,
				&agreement.RateType,
				&agreement.PaymentMethod,
				&agreement.Version,
				&agreement.ClientApprovedAt,
				&agreement.CleanerApprovedAt,
				&agreement.CreatedAt,
				&agreement.UpdatedAt,
			)
		}
	}

	if err != nil {
		return nil, err
	}

	if err := tx.Commit(); err != nil {
		return nil, err
	}

	return agreement, nil
}
func (r *SQLRateAgreementRepository) Approve(
	ctx context.Context,
	bookingID uint,
	userID uint,
	expectedVersion int,
) (*RateAgreement, error) {
	if bookingID == 0 || userID == 0 || expectedVersion <= 0 {
		return nil, ErrInvalidRateAgreement
	}

	tx, err := r.db.BeginTx(ctx, nil)
	if err != nil {
		return nil, err
	}
	defer tx.Rollback()

	var status string
	var clientID, cleanerID uint

	err = tx.QueryRowContext(ctx, `
        SELECT status, client_id, cleaner_id
        FROM bookings
        WHERE id = $1
        FOR UPDATE
    `, bookingID).Scan(&status, &clientID, &cleanerID)

	if errors.Is(err, sql.ErrNoRows) {
		return nil, ErrRateAgreementNotFound
	}
	if err != nil {
		return nil, err
	}

	if status != "pending" {
		return nil, ErrRateAgreementConflict
	}

	if clientID == cleanerID ||
		(userID != clientID && userID != cleanerID) {
		return nil, ErrRateAgreementConflict
	}

	agreement := &RateAgreement{}

	err = tx.QueryRowContext(ctx, `
        SELECT
            id, booking_id, amount_pence, currency,
            rate_type, payment_method, version,
            client_approved_at, cleaner_approved_at,
            created_at, updated_at
        FROM booking_rate_agreements
        WHERE booking_id = $1
        FOR UPDATE
    `, bookingID).Scan(
		&agreement.ID,
		&agreement.BookingID,
		&agreement.AmountPence,
		&agreement.Currency,
		&agreement.RateType,
		&agreement.PaymentMethod,
		&agreement.Version,
		&agreement.ClientApprovedAt,
		&agreement.CleanerApprovedAt,
		&agreement.CreatedAt,
		&agreement.UpdatedAt,
	)

	if errors.Is(err, sql.ErrNoRows) {
		return nil, ErrRateAgreementNotFound
	}
	if err != nil {
		return nil, err
	}

	if agreement.Version != expectedVersion {
		return nil, ErrRateAgreementConflict
	}

	if userID == clientID && agreement.ClientApprovedAt == nil {
		err = tx.QueryRowContext(ctx, `
            UPDATE booking_rate_agreements
            SET client_approved_at = NOW(),
                updated_at = NOW()
            WHERE booking_id = $1
            RETURNING client_approved_at, updated_at
        `, bookingID).Scan(
			&agreement.ClientApprovedAt,
			&agreement.UpdatedAt,
		)
	}

	if userID == cleanerID && agreement.CleanerApprovedAt == nil {
		err = tx.QueryRowContext(ctx, `
            UPDATE booking_rate_agreements
            SET cleaner_approved_at = NOW(),
                updated_at = NOW()
            WHERE booking_id = $1
            RETURNING cleaner_approved_at, updated_at
        `, bookingID).Scan(
			&agreement.CleanerApprovedAt,
			&agreement.UpdatedAt,
		)
	}

	if err != nil {
		return nil, err
	}

	if err := tx.Commit(); err != nil {
		return nil, err
	}

	return agreement, nil
}
