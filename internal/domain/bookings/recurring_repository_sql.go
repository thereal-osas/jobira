package bookings

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"github.com/rodrigueghenda/jobira/internal/domain/favorites"
	"github.com/rodrigueghenda/jobira/internal/domain/subscriptionaccess"
	"strings"
	"time"

	"github.com/rodrigueghenda/jobira/internal/bookingsecurity"
)

type SQLRecurringBookingRepository struct {
	db *sql.DB
}

func NewSQLRecurringBookingRepository(
	db *sql.DB,
) *SQLRecurringBookingRepository {
	return &SQLRecurringBookingRepository{db: db}
}

func (r *SQLRecurringBookingRepository) CreateSeriesWithBookings(
	ctx context.Context,
	params CreateRecurringSeriesParams,
) (*RecurringBookingSeriesResponse, error) {
	if params.ClientID == 0 ||
		params.CleanerID == 0 ||
		params.JobID == 0 ||
		len(params.Slots) == 0 ||
		len(params.Slots) > maxRecurringOccurrences || params.BufferMinutes < 0 {
		return nil, ErrInvalidRecurringSchedule
	}

	tx, err := r.db.BeginTx(ctx, nil)
	if err != nil {
		return nil, err
	}
	defer tx.Rollback()

	// Serialise recurring booking creation for each cleaner.
	// Single-booking creation must adopt the same lock.
	if _, err := tx.ExecContext(
		ctx,
		"SELECT pg_advisory_xact_lock($1, $2)",
		int64(203),
		int64(params.CleanerID),
	); err != nil {
		return nil, fmt.Errorf("lock cleaner schedule: %w", err)
	}

	if _, err := tx.ExecContext(ctx, `
    SELECT pg_advisory_xact_lock(
        hashtextextended('jobira:dealflow:job:' || $1::text, 0)
    )
`, params.JobID); err != nil {
		return nil, fmt.Errorf("lock recurring DealFlow contract: %w", err)
	}

	if err := bookingsecurity.LockBookingUsers(
		ctx,
		tx,
		params.ClientID,
		params.CleanerID,
	); err != nil {
		if errors.Is(err, bookingsecurity.ErrForbidden) {
			return nil, ErrForbidden
		}
		return nil, err
	}

	if err := bookingsecurity.LockPermissions(
		ctx,
		tx,
		params.ClientID,
		params.HiringCompanyID,
		params.PropertyID,
	); err != nil {
		if errors.Is(err, bookingsecurity.ErrForbidden) {
			return nil, ErrForbidden
		}
		return nil, err
	}

	allowed, entitlementErr := subscriptionaccess.CanUseRepeatBookingInTransaction(
		ctx,
		tx,
		params.ClientID,
	)
	if entitlementErr != nil {
		return nil, entitlementErr
	}
	if !allowed {
		return nil, ErrForbidden
	}

	if err := bookingsecurity.LockJobAttribution(
		ctx,
		tx,
		params.JobID,
		params.ClientID,
		params.HiringCompanyID,
		params.PropertyID,
	); err != nil {
		if errors.Is(err, bookingsecurity.ErrForbidden) {
			return nil, ErrForbidden
		}
		return nil, err
	}

	if params.ApplicationID != nil {
		var applicationID uint

		err := tx.QueryRowContext(ctx, `
        SELECT id
        FROM applications
        WHERE id = $1
          AND job_id = $2
          AND cleaner_id = $3
        FOR SHARE
    `, *params.ApplicationID, params.JobID, params.CleanerID).
			Scan(&applicationID)

		if errors.Is(err, sql.ErrNoRows) {
			return nil, ErrForbidden
		}

		if err != nil {
			return nil, fmt.Errorf(
				"validate recurring application attribution: %w", err,
			)
		}
	}

	if err := favorites.AuthorizeTalentPoolBookingInTransaction(
		ctx,
		tx,
		params.JobID,
		params.ClientID,
		params.CleanerID,
		params.ApplicationID,
	); err != nil {
		switch {
		case errors.Is(err, favorites.ErrInvalidInput):
			return nil, ErrInvalidInput
		case errors.Is(err, favorites.ErrTalentForbidden),
			errors.Is(err, favorites.ErrTalentSubscription),
			errors.Is(err, favorites.ErrCleanerTalentSubscription):
			return nil, ErrForbidden
		default:
			return nil, err
		}
	}

	agreement, err := loadRecurringDealFlowAgreement(
		ctx, tx, params,
	)
	if err != nil {
		return nil, err
	}
	for _, slot := range params.Slots {
		if !slot.EndAt.After(slot.StartAt) ||
			!slot.StartAt.After(time.Now()) {
			return nil, ErrInvalidRecurringSchedule
		}
		buffer := time.Duration(params.BufferMinutes) * time.Minute
		conflictStart := slot.StartAt.Add(-buffer)
		conflictEnd := slot.EndAt.Add(buffer)

		var conflict bool

		err := tx.QueryRowContext(
			ctx,
			`SELECT EXISTS (
SELECT 1
FROM bookings
WHERE cleaner_id = $1
  AND status IN (
'pending',
'confirmed',
'in_progress'
  )
  AND scheduled_at IS NOT NULL
  AND scheduled_end_at IS NOT NULL
  AND scheduled_at < $3
  AND scheduled_end_at > $2
)`,
			params.CleanerID, conflictStart, conflictEnd).Scan(&conflict)

		if err != nil {
			return nil, fmt.Errorf(
				"check recurring booking conflict: %w",
				err,
			)
		}

		if conflict {
			return nil, ErrBookingConflict
		}
	}

	series := RecurringBookingSeries{
		ClientID:        params.ClientID,
		CleanerID:       params.CleanerID,
		JobID:           params.JobID,
		PropertyID:      params.PropertyID,
		ApplicationID:   params.ApplicationID,
		Frequency:       strings.ToLower(strings.TrimSpace(params.Frequency)),
		Timezone:        strings.TrimSpace(params.Timezone),
		LocalStartTime:  params.LocalStartTime,
		DurationMinutes: params.DurationMinutes,
		StartsOn:        params.StartsOn,
		EndsOn:          params.EndsOn,
		Status:          "active",
	}

	err = tx.QueryRowContext(
		ctx,
		`INSERT INTO booking_recurring_series (
client_id,
cleaner_id,
job_id,
application_id,
frequency,
timezone,
local_start_time,
duration_minutes,
starts_on,
ends_on,
status, property_id
)
VALUES (
$1, $2, $3, $4, $5, $6,
$7, $8, $9, $10, $11, $12
)
RETURNING id, created_at, updated_at`,
		series.ClientID,
		series.CleanerID,
		series.JobID,
		series.ApplicationID,
		series.Frequency,
		series.Timezone,
		series.LocalStartTime,
		series.DurationMinutes,
		series.StartsOn,
		series.EndsOn,
		series.Status,
		series.PropertyID,
	).Scan(
		&series.ID,
		&series.CreatedAt,
		&series.UpdatedAt,
	)
	if err != nil {
		return nil, fmt.Errorf("create recurring series: %w", err)
	}

	occurrences := make(
		[]RecurringBookingOccurrence,
		0,
		len(params.Slots),
	)

	for _, slot := range params.Slots {
		if !slot.EndAt.After(slot.StartAt) ||
			!slot.StartAt.After(time.Now()) {
			return nil, ErrInvalidRecurringSchedule
		}

		var bookingID uint

		err = tx.QueryRowContext(
			ctx,
			`INSERT INTO bookings (
job_id,
application_id,
client_id,
cleaner_id,
hiring_company_id,
recurring_series_id,
status,
scheduled_at,
scheduled_end_at,
created_at,
updated_at, property_id
)
VALUES (
$1, $2, $3, $4, $5, $6,
'pending', $7, $8, NOW(), NOW(), $9
)
RETURNING id`,
			params.JobID,
			params.ApplicationID,
			params.ClientID,
			params.CleanerID,
			params.HiringCompanyID,
			series.ID,
			slot.StartAt,
			slot.EndAt,
			params.PropertyID,
		).Scan(&bookingID)

		if err != nil {
			return nil, fmt.Errorf(
				"create recurring occurrence: %w",
				err,
			)
		}

		attached := false

		if agreement != nil && len(occurrences) == 0 {
			attached, err = attachInitialRecurringDealFlow(
				ctx, tx, params, bookingID,
			)
			if err != nil {
				return nil, err
			}
		}

		if !attached {
			if err := persistRecurringDealFlowAgreement(
				ctx, tx, bookingID, agreement,
			); err != nil {
				return nil, err
			}
		}

		occurrences = append(
			occurrences,
			RecurringBookingOccurrence{
				BookingID:      bookingID,
				SeriesID:       series.ID,
				PropertyID:     params.PropertyID,
				ScheduledAt:    slot.StartAt,
				ScheduledEndAt: slot.EndAt,
				Status:         "pending",
			},
		)
	}

	if err := tx.Commit(); err != nil {
		return nil, fmt.Errorf("commit recurring series: %w", err)
	}

	return &RecurringBookingSeriesResponse{
		Series:      series,
		Occurrences: occurrences,
	}, nil
}

var _ RecurringBookingRepository = (*SQLRecurringBookingRepository)(nil)

var _ = errors.Is
