package propertyprofiles

import (
	"context"
	"database/sql"
	"time"
)

const PropertyScheduleLimit = 200

type PropertyScheduledCleaning struct {
	BookingID                 uint       `json:"booking_id"`
	PropertyID                uint       `json:"property_id"`
	PropertyName              string     `json:"property_name"`
	PropertyPurpose           string     `json:"property_purpose"`
	CleanerID                 uint       `json:"cleaner_id"`
	Status                    string     `json:"status"`
	ScheduledAt               *time.Time `json:"scheduled_at,omitempty"`
	ClientConfirmedCompletion bool       `json:"client_confirmed_completion"`
	AttentionStatus           string     `json:"attention_status"`
}

type PropertyOutstandingWork struct {
	AwaitingConfirmation           int `json:"awaiting_confirmation"`
	UpcomingCleaning               int `json:"upcoming_cleaning"`
	OverdueCleaning                int `json:"overdue_cleaning"`
	CleaningInProgress             int `json:"cleaning_in_progress"`
	AwaitingCompletionConfirmation int `json:"awaiting_completion_confirmation"`
	MissingSchedule                int `json:"missing_schedule"`
}

type PropertyReadinessSchedule struct {
	OwnerID       uint                        `json:"owner_id"`
	GeneratedAt   time.Time                   `json:"generated_at"`
	ScheduleLimit int                         `json:"schedule_limit"`
	HasMore       bool                        `json:"has_more"`
	Outstanding   PropertyOutstandingWork     `json:"outstanding"`
	Bookings      []PropertyScheduledCleaning `json:"bookings"`
}

func propertyScheduleAttention(
	entry PropertyScheduledCleaning,
	now time.Time,
) string {
	switch entry.Status {
	case "pending":
		return "awaiting_confirmation"

	case "confirmed":
		if entry.ScheduledAt == nil {
			return "missing_schedule"
		}

		if entry.ScheduledAt.Before(now) {
			return "overdue_cleaning"
		}

		return "upcoming_cleaning"

	case "in_progress":
		return "cleaning_in_progress"

	case "completed", "closed":
		if !entry.ClientConfirmedCompletion {
			return "awaiting_completion_confirmation"
		}
	}

	return "none"
}

func (r *SQLRepository) GetPropertyReadinessSchedule(
	ctx context.Context,
	ownerID uint,
) (PropertyReadinessSchedule, error) {
	result := PropertyReadinessSchedule{
		OwnerID:       ownerID,
		ScheduleLimit: PropertyScheduleLimit,
		Bookings:      make([]PropertyScheduledCleaning, 0),
	}

	if ownerID == 0 {
		return result, ErrInvalidInput
	}

	tx, err := r.db.BeginTx(ctx, &sql.TxOptions{
		Isolation: sql.LevelRepeatableRead,
		ReadOnly:  true,
	})

	if err != nil {
		return result, err
	}

	defer tx.Rollback()

	if err := authorizePropertyReadiness(
		ctx, tx, ownerID,
	); err != nil {
		return result, err
	}

	err = tx.QueryRowContext(ctx,
		"SELECT transaction_timestamp()",
	).Scan(&result.GeneratedAt)

	if err != nil {
		return result, err
	}

	result.GeneratedAt = result.GeneratedAt.UTC()

	const scope = `
        FROM bookings b
        JOIN property_profiles p ON p.id = b.property_id
        WHERE p.owner_user_id = $1
          AND b.client_id = $1
          AND b.hiring_company_id IS NULL
          AND p.company_id IS NULL
          AND p.is_active = TRUE
          AND (
              p.property_purpose IN (
                  'rental_cleaning',
                  'airbnb_cleaning',
                  'commercial_cleaning'
              )
              OR p.property_purpose IS NULL
          )
    `

	err = tx.QueryRowContext(ctx, `
        SELECT
            COUNT(*) FILTER (
                WHERE b.status = 'pending'
            ),
            COUNT(*) FILTER (
                WHERE b.status = 'confirmed'
                  AND b.scheduled_at >= $2
            ),
            COUNT(*) FILTER (
                WHERE b.status = 'confirmed'
                  AND b.scheduled_at < $2
            ),
            COUNT(*) FILTER (
                WHERE b.status = 'in_progress'
            ),
            COUNT(*) FILTER (
                WHERE b.status IN ('completed','closed')
                  AND NOT COALESCE(
                      b.client_confirmed_completion,FALSE
                  )
            ),
            COUNT(*) FILTER (
                WHERE b.status = 'confirmed'
                  AND b.scheduled_at IS NULL
            )
    `+scope, ownerID, result.GeneratedAt).Scan(
		&result.Outstanding.AwaitingConfirmation,
		&result.Outstanding.UpcomingCleaning,
		&result.Outstanding.OverdueCleaning,
		&result.Outstanding.CleaningInProgress,
		&result.Outstanding.AwaitingCompletionConfirmation,
		&result.Outstanding.MissingSchedule,
	)

	if err != nil {
		return result, err
	}

	rows, err := tx.QueryContext(ctx, `
        SELECT
            b.id,
            p.id,
            p.name,
            COALESCE(p.property_purpose,''),
            b.cleaner_id,
            b.status,
            b.scheduled_at,
            COALESCE(b.client_confirmed_completion,FALSE)
    `+scope+`
          AND (
              b.status IN ('pending','confirmed','in_progress')
              OR (
                  b.status IN ('completed','closed')
                  AND NOT COALESCE(
                      b.client_confirmed_completion,FALSE
                  )
              )
          )
        ORDER BY
            CASE
                WHEN b.status = 'confirmed'
                    AND b.scheduled_at < $2 THEN 0
                WHEN b.status = 'in_progress' THEN 1
                WHEN b.status IN ('completed','closed') THEN 2
                WHEN b.status = 'confirmed'
                    AND b.scheduled_at IS NULL THEN 3
                WHEN b.status = 'pending' THEN 4
                ELSE 5
            END,
            b.scheduled_at ASC NULLS LAST,
            b.id ASC
        LIMIT $3
    `, ownerID, result.GeneratedAt, PropertyScheduleLimit+1)

	if err != nil {
		return result, err
	}

	defer rows.Close()

	for rows.Next() {
		var entry PropertyScheduledCleaning

		err := rows.Scan(
			&entry.BookingID,
			&entry.PropertyID,
			&entry.PropertyName,
			&entry.PropertyPurpose,
			&entry.CleanerID,
			&entry.Status,
			&entry.ScheduledAt,
			&entry.ClientConfirmedCompletion,
		)

		if err != nil {
			return result, err
		}

		if len(result.Bookings) >= PropertyScheduleLimit {
			result.HasMore = true
			continue
		}

		if entry.ScheduledAt != nil {
			value := entry.ScheduledAt.UTC()
			entry.ScheduledAt = &value
		}

		entry.AttentionStatus = propertyScheduleAttention(
			entry, result.GeneratedAt,
		)

		result.Bookings = append(result.Bookings, entry)
	}

	if err := rows.Err(); err != nil {
		return result, err
	}

	if err := rows.Close(); err != nil {
		return result, err
	}

	if err := tx.Commit(); err != nil {
		return PropertyReadinessSchedule{}, err
	}

	return result, nil
}
