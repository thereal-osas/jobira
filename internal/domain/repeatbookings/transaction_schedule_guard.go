package repeatbookings

import (
	"context"
	"database/sql"
	"fmt"
	"time"

	"github.com/rodrigueghenda/jobira/internal/domain/subscriptionaccess"
)

func validateBookAgainSchedule(input BookAgainTransaction) error {
	if input.OriginalBookingID == 0 ||
		input.ClientID == 0 ||
		input.CleanerID == 0 ||
		input.JobID == 0 ||
		!input.ScheduledAt.After(time.Now()) ||
		!input.ScheduledEndAt.After(input.ScheduledAt) ||
		input.BufferMinutes < 0 {
		return ErrInvalidInput
	}

	return nil
}

func guardBookAgainSchedule(
	ctx context.Context,
	tx *sql.Tx,
	input BookAgainTransaction,
) error {
	// Share the ordinary and recurring booking scheduling lock.
	if _, err := tx.ExecContext(
		ctx,
		"SELECT pg_advisory_xact_lock($1, $2)",
		int64(203),
		int64(input.CleanerID),
	); err != nil {
		return fmt.Errorf("lock cleaner schedule: %w", err)
	}

	// Revalidate after waiting for the scheduling lock.
	if err := validateBookAgainSchedule(input); err != nil {
		return err
	}

	if err := lockBookAgainSecurity(ctx, tx, input); err != nil {
		return err
	}

	eligible, err := subscriptionaccess.CanUseRepeatBookingInTransaction(
		ctx, tx, input.ClientID,
	)
	if err != nil {
		return fmt.Errorf("check repeat booking entitlement: %w", err)
	}
	if !eligible {
		return ErrForbidden
	}

	buffer := time.Duration(input.BufferMinutes) * time.Minute

	conflictStart := input.ScheduledAt.Add(-buffer)
	conflictEnd := input.ScheduledEndAt.Add(buffer)

	var conflict bool

	err = tx.QueryRowContext(
		ctx,
		`SELECT EXISTS (
            SELECT 1
            FROM bookings
            WHERE cleaner_id = $1
              AND status IN ('pending', 'confirmed', 'in_progress')
              AND scheduled_at IS NOT NULL
              AND scheduled_end_at IS NOT NULL
              AND scheduled_at < $3
              AND scheduled_end_at > $2
        )`,
		input.CleanerID,
		conflictStart,
		conflictEnd,
	).Scan(&conflict)

	if err != nil {
		return fmt.Errorf("check repeat booking conflict: %w", err)
	}

	if conflict {
		return ErrCleanerUnavailable
	}

	return nil
}
