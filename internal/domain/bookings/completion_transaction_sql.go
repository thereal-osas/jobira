package bookings

import (
	"context"
	"database/sql"
	"errors"
	"time"
)

func (r *SQLRepository) CompleteWithJobTransaction(
	ctx context.Context,
	bookingID uint,
	jobID uint,
	cleanerID uint,
) error {
	if bookingID == 0 || jobID == 0 || cleanerID == 0 {
		return ErrInvalidInput
	}

	tx, err := r.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}

	defer tx.Rollback()

	var jobStatus string

	err = tx.QueryRowContext(ctx, `
        SELECT status
        FROM jobs
        WHERE id = $1
        FOR UPDATE
    `, jobID).Scan(&jobStatus)

	if errors.Is(err, sql.ErrNoRows) {
		return ErrBookingConflict
	}

	if err != nil {
		return err
	}

	switch jobStatus {
	case "open", "paused", "closed", "completed":
		// Preserve existing booked-job lifecycle compatibility.
	default:
		return ErrBookingConflict
	}

	now := time.Now().UTC()

	result, err := tx.ExecContext(ctx, `
        UPDATE bookings
        SET status = 'completed',
            completed_at = $1,
            updated_at = $1
        WHERE id = $2
          AND job_id = $3
          AND cleaner_id = $4
          AND status IN ('confirmed', 'in_progress')
    `, now, bookingID, jobID, cleanerID)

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

	if jobStatus != "completed" {
		result, err = tx.ExecContext(ctx, `
            UPDATE jobs
            SET status = 'completed',
                updated_at = $1
            WHERE id = $2
              AND status = $3
        `, now, jobID, jobStatus)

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
	}

	return tx.Commit()
}
