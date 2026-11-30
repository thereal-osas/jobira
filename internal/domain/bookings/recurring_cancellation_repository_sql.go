package bookings

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"strings"
	"time"
)

func (r *SQLRecurringBookingRepository) CancelRecurringSeries(
	ctx context.Context,
	params CancelRecurringSeriesParams,
) (*CancelRecurringSeriesResult, error) {
	reason := strings.TrimSpace(params.Reason)

	if params.SeriesID == 0 || params.UserID == 0 || reason == "" {
		return nil, ErrInvalidInput
	}

	tx, err := r.db.BeginTx(ctx, nil)
	if err != nil {
		return nil, err
	}
	defer tx.Rollback()

	var clientID, cleanerID uint
	var status string

	err = tx.QueryRowContext(ctx, `
        SELECT client_id, cleaner_id, status
        FROM booking_recurring_series
        WHERE id = $1
        FOR UPDATE
    `, params.SeriesID).Scan(
		&clientID,
		&cleanerID,
		&status,
	)

	if errors.Is(err, sql.ErrNoRows) {
		return nil, ErrBookingNotFound
	}
	if err != nil {
		return nil, fmt.Errorf("load recurring series: %w", err)
	}

	if params.Role != "admin" &&
		params.UserID != clientID &&
		params.UserID != cleanerID {
		return nil, ErrForbidden
	}

	if status != "active" {
		return nil, ErrBookingConflict
	}

	now := time.Now().UTC()

	// Lock all occurrences and capture their original statuses.
	rows, err := tx.QueryContext(ctx, `
SELECT id, status, scheduled_at
FROM bookings
WHERE recurring_series_id = $1
ORDER BY id
FOR UPDATE
`, params.SeriesID)
	if err != nil {
		return nil, fmt.Errorf("lock recurring occurrences: %w", err)
	}

	previousStatuses := make(map[uint]string)

	for rows.Next() {
		var bookingID uint
		var bookingStatus string
		var scheduledAt sql.NullTime

		if err := rows.Scan(
			&bookingID,
			&bookingStatus,
			&scheduledAt,
		); err != nil {
			rows.Close()
			return nil, err
		}

		if scheduledAt.Valid &&
			scheduledAt.Time.After(now) &&
			(bookingStatus == "pending" || bookingStatus == "confirmed") {
			previousStatuses[bookingID] = bookingStatus
		}
	}

	if err := rows.Err(); err != nil {
		rows.Close()
		return nil, err
	}
	if err := rows.Close(); err != nil {
		return nil, err
	}

	// RETURNING identifies only the appointments actually updated.
	cancelledRows, err := tx.QueryContext(ctx, `
UPDATE bookings
SET status = 'cancelled',
cancelled_at = $1,
cancellation_reason = $2,
cancelled_by = $3,
updated_at = $1
WHERE recurring_series_id = $4
  AND scheduled_at > $1
  AND status IN ('pending', 'confirmed')
RETURNING id
`, now, reason, params.UserID, params.SeriesID)
	if err != nil {
		return nil, fmt.Errorf("cancel recurring occurrences: %w", err)
	}

	var occurrences []CancelledRecurringOccurrence

	for cancelledRows.Next() {
		var bookingID uint

		if err := cancelledRows.Scan(&bookingID); err != nil {
			cancelledRows.Close()
			return nil, err
		}

		previousStatus, ok := previousStatuses[bookingID]
		if !ok {
			cancelledRows.Close()
			return nil, fmt.Errorf(
				"missing previous status for booking %d",
				bookingID,
			)
		}

		occurrences = append(occurrences, CancelledRecurringOccurrence{
			BookingID:      bookingID,
			PreviousStatus: previousStatus,
		})
	}

	if err := cancelledRows.Err(); err != nil {
		cancelledRows.Close()
		return nil, err
	}
	if err := cancelledRows.Close(); err != nil {
		return nil, err
	}

	_, err = tx.ExecContext(ctx, `
        UPDATE booking_recurring_series
        SET status = 'cancelled',
            updated_at = $1
        WHERE id = $2
    `, now, params.SeriesID)
	if err != nil {
		return nil, fmt.Errorf("cancel recurring series: %w", err)
	}

	if err := tx.Commit(); err != nil {
		return nil, fmt.Errorf("commit recurring cancellation: %w", err)
	}

	return &CancelRecurringSeriesResult{
		ClientID:          clientID,
		CleanerID:         cleanerID,
		SeriesID:          params.SeriesID,
		CancelledBookings: len(occurrences),
		Occurrences:       occurrences,
		Status:            "cancelled",
	}, nil
}

var _ RecurringBookingCancellationRepository = (*SQLRecurringBookingRepository)(nil)
