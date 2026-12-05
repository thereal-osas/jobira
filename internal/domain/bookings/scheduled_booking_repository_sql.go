package bookings

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/rodrigueghenda/jobira/internal/bookingsecurity"
)

func (r *SQLRepository) CreateScheduled(
	ctx context.Context,
	booking *Booking,
	bufferMinutes int,
) error {
	if booking == nil ||
		booking.ClientID == 0 ||
		booking.CleanerID == 0 ||
		booking.JobID == 0 ||
		booking.ScheduledAt == nil ||
		booking.ScheduledEndAt == nil ||
		!booking.ScheduledEndAt.After(*booking.ScheduledAt) ||
		!booking.ScheduledAt.After(time.Now()) ||
		bufferMinutes < 0 {
		return ErrInvalidInput
	}

	tx, err := r.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()

	if _, err := tx.ExecContext(ctx, `
        SELECT pg_advisory_xact_lock(
            hashtextextended('jobira:dealflow:job:' || $1::text, 0)
        )
    `, booking.JobID); err != nil {
		return err
	}

	// Use the same lock as recurring booking creation.
	if _, err := tx.ExecContext(
		ctx,
		"SELECT pg_advisory_xact_lock($1, $2)",
		int64(203),
		int64(booking.CleanerID),
	); err != nil {
		return fmt.Errorf("lock cleaner schedule: %w", err)
	}

	if err := bookingsecurity.LockBookingUsers(
		ctx,
		tx,
		booking.ClientID,
		booking.CleanerID,
	); err != nil {
		if errors.Is(err, bookingsecurity.ErrForbidden) {
			return ErrForbidden
		}
		return err
	}

	if err := bookingsecurity.LockPermissions(
		ctx,
		tx,
		booking.ClientID,
		booking.HiringCompanyID,
		booking.PropertyID,
	); err != nil {
		if errors.Is(err, bookingsecurity.ErrForbidden) {
			return ErrForbidden
		}
		return err
	}

	if err := bookingsecurity.LockJobAttribution(
		ctx,
		tx,
		booking.JobID,
		booking.ClientID,
		booking.HiringCompanyID,
		booking.PropertyID,
	); err != nil {
		if errors.Is(err, bookingsecurity.ErrForbidden) {
			return ErrForbidden
		}
		return err
	}

	buffer := time.Duration(bufferMinutes) * time.Minute
	conflictStart := booking.ScheduledAt.Add(-buffer)
	conflictEnd := booking.ScheduledEndAt.Add(buffer)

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
		booking.CleanerID,
		conflictStart,
		conflictEnd,
	).Scan(&conflict)

	if err != nil {
		return fmt.Errorf("check scheduled booking conflict: %w", err)
	}

	if conflict {
		return ErrBookingConflict
	}

	now := time.Now()

	var persistedID uint
	var persistedCreatedAt time.Time
	var persistedUpdatedAt time.Time

	err = tx.QueryRowContext(
		ctx,
		`INSERT INTO bookings (
            job_id,
            property_id,
            application_id,
            client_id,
            cleaner_id,
            hiring_company_id,
            provider_company_id,
            status,
            scheduled_at,
            scheduled_end_at,
            created_at,
            updated_at
        )
        VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, $11)
        RETURNING id, created_at, updated_at`,
		booking.JobID,
		booking.PropertyID,
		booking.ApplicationID,
		booking.ClientID,
		booking.CleanerID,
		booking.HiringCompanyID,
		booking.ProviderCompanyID,
		booking.Status,
		booking.ScheduledAt,
		booking.ScheduledEndAt,
		now,
	).Scan(
		&persistedID,
		&persistedCreatedAt,
		&persistedUpdatedAt,
	)

	if err != nil {
		if strings.Contains(strings.ToLower(err.Error()), "duplicate key") {
			return ErrBookingExists
		}
		return mapBookingConfirmationError(err)
	}

	if err := attachDealFlowAgreement(ctx, tx, booking, persistedID); err != nil {
		return err
	}
	if err := tx.Commit(); err != nil {
		return fmt.Errorf("commit scheduled booking: %w", err)
	}

	booking.ID = persistedID
	booking.CreatedAt = persistedCreatedAt
	booking.UpdatedAt = persistedUpdatedAt

	return nil
}

var _ ScheduledBookingCreator = (*SQLRepository)(nil)
var _ = errors.Is
