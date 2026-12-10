package bookings

import (
	"context"
	"database/sql"
	"errors"
	"time"
)

// checkConfirmationSchedule must run inside the booking confirmation
// transaction. Callers must already hold the target booking's row lock.
//
// The cleaner row lock serializes confirmation checks for the same cleaner.
func checkConfirmationSchedule(
	ctx context.Context,
	tx *sql.Tx,
	bookingID uint,
	cleanerID uint,
	startAt sql.NullTime,
	endAt sql.NullTime,
) error {
	if bookingID == 0 || cleanerID == 0 {
		return ErrInvalidInput
	}

	// Existing legacy bookings may have no scheduled times.
	// A partially specified schedule is invalid.
	if !startAt.Valid && !endAt.Valid {
		return nil
	}

	if !startAt.Valid || !endAt.Valid ||
		!endAt.Time.After(startAt.Time) {
		return ErrInvalidInput
	}

	var lockedCleanerID uint

	err := tx.QueryRowContext(ctx, `
        SELECT id
        FROM users
        WHERE id = $1
        FOR UPDATE
    `, cleanerID).Scan(&lockedCleanerID)

	if errors.Is(err, sql.ErrNoRows) {
		return ErrBookingConflict
	}
	if err != nil {
		return err
	}

	var bufferMinutes int

	err = tx.QueryRowContext(ctx, `
        SELECT COALESCE(
            (
                SELECT buffer_minutes
                FROM availability_settings
                WHERE cleaner_id = $1
            ),
            30
        )
    `, cleanerID).Scan(&bufferMinutes)

	if err != nil {
		return err
	}

	if bufferMinutes < 0 {
		return ErrInvalidInput
	}

	buffer := time.Duration(bufferMinutes) * time.Minute

	conflictStart := startAt.Time.Add(-buffer)
	conflictEnd := endAt.Time.Add(buffer)

	var conflict bool

	err = tx.QueryRowContext(ctx, `
        SELECT EXISTS (
            SELECT 1
            FROM bookings
            WHERE cleaner_id = $1
              AND id <> $2
              AND status IN ('confirmed', 'in_progress')
              AND scheduled_at IS NOT NULL
              AND scheduled_end_at IS NOT NULL
              AND scheduled_at < $4
              AND scheduled_end_at > $3
        )
    `,
		cleanerID,
		bookingID,
		conflictStart,
		conflictEnd,
	).Scan(&conflict)

	if err != nil {
		return err
	}

	if conflict {
		return ErrBookingConflict
	}

	return nil
}
