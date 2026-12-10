package propertyprofiles

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"time"
)

const PropertyCleaningHistoryLimit = 100

type PropertyCleaningHistoryEntry struct {
	BookingID                 uint       `json:"booking_id"`
	JobID                     uint       `json:"job_id"`
	CleanerID                 uint       `json:"cleaner_id"`
	ProviderCompanyID         *uint      `json:"provider_company_id,omitempty"`
	Status                    string     `json:"status"`
	ScheduledAt               *time.Time `json:"scheduled_at,omitempty"`
	CompletedAt               *time.Time `json:"completed_at,omitempty"`
	ClosedAt                  *time.Time `json:"closed_at,omitempty"`
	ClientConfirmedCompletion bool       `json:"client_confirmed_completion"`
	ClientRating              *int       `json:"client_rating,omitempty"`
	ClientWouldHireAgain      *bool      `json:"client_would_hire_again,omitempty"`
	RepeatBookingCandidate    bool       `json:"repeat_booking_candidate"`
}

type PropertyCleaningHistory struct {
	Memory                PropertyCleaningMemory         `json:"memory"`
	Bookings              []PropertyCleaningHistoryEntry `json:"bookings"`
	LatestRepeatBookingID *uint                          `json:"latest_repeat_booking_id,omitempty"`
	HistoryLimit          int                            `json:"history_limit"`
}

type PropertyRepeatBookingPreparation struct {
	PropertyID                       uint   `json:"property_id"`
	OriginalBookingID                uint   `json:"original_booking_id"`
	CleanerID                        uint   `json:"cleaner_id"`
	CurrentCleaningInstructions      string `json:"current_cleaning_instructions"`
	BookingRequestPath               string `json:"booking_request_path"`
	RequiresAvailabilityConfirmation bool   `json:"requires_availability_confirmation"`
}

func propertyRepeatBookingCandidate(
	status string,
	cleanerID uint,
) bool {
	return cleanerID > 0 &&
		(status == "completed" || status == "closed")
}

func (r *SQLRepository) GetPropertyCleaningHistory(
	ctx context.Context,
	ownerID, propertyID uint,
) (PropertyCleaningHistory, error) {
	result := PropertyCleaningHistory{
		Bookings:     make([]PropertyCleaningHistoryEntry, 0),
		HistoryLimit: PropertyCleaningHistoryLimit,
	}

	if ownerID == 0 || propertyID == 0 {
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

	err = tx.QueryRowContext(ctx, `
        SELECT
            p.id,
            p.name,
            COALESCE(p.cleaning_instructions, ''),
            p.updated_at
        FROM property_profiles p
        JOIN users u ON u.id = p.owner_user_id
        WHERE p.id = $1
          AND p.owner_user_id = $2
          AND p.company_id IS NULL
          AND p.is_active = TRUE
          AND (
              p.property_purpose = 'personal_cleaning'
              OR p.property_purpose IS NULL
          )
          AND u.role = 'client'
          AND u.account_family = 'household'
          AND u.account_status = 'active'
    `, propertyID, ownerID).Scan(
		&result.Memory.PropertyID,
		&result.Memory.PropertyName,
		&result.Memory.CleaningInstructions,
		&result.Memory.UpdatedAt,
	)

	if errors.Is(err, sql.ErrNoRows) {
		return result, ErrPropertyNotFound
	}

	if err != nil {
		return result, err
	}

	rows, err := tx.QueryContext(ctx, `
        SELECT
            b.id,
            b.job_id,
            b.cleaner_id,
            b.provider_company_id,
            b.status,
            b.scheduled_at,
            b.completed_at,
            b.closed_at,
            b.client_confirmed_completion,
            b.client_rating,
            b.client_would_hire_again
        FROM bookings b
        WHERE b.property_id = $1
          AND b.client_id = $2
          AND b.hiring_company_id IS NULL
          AND b.status IN ('completed', 'closed')
        ORDER BY
            COALESCE(
                b.closed_at,
                b.completed_at,
                b.scheduled_at,
                b.created_at
            ) DESC,
            b.id DESC
        LIMIT $3
    `, propertyID, ownerID, PropertyCleaningHistoryLimit)

	if err != nil {
		return result, err
	}
	defer rows.Close()

	for rows.Next() {
		var entry PropertyCleaningHistoryEntry

		err := rows.Scan(
			&entry.BookingID,
			&entry.JobID,
			&entry.CleanerID,
			&entry.ProviderCompanyID,
			&entry.Status,
			&entry.ScheduledAt,
			&entry.CompletedAt,
			&entry.ClosedAt,
			&entry.ClientConfirmedCompletion,
			&entry.ClientRating,
			&entry.ClientWouldHireAgain,
		)
		if err != nil {
			return result, err
		}

		entry.RepeatBookingCandidate =
			propertyRepeatBookingCandidate(
				entry.Status, entry.CleanerID,
			)

		if entry.RepeatBookingCandidate &&
			result.LatestRepeatBookingID == nil {
			id := entry.BookingID
			result.LatestRepeatBookingID = &id
		}

		result.Bookings = append(result.Bookings, entry)
	}

	if err := rows.Err(); err != nil {
		return result, err
	}

	if err := rows.Close(); err != nil {
		return result, err
	}

	if err := tx.Commit(); err != nil {
		return PropertyCleaningHistory{}, err
	}

	return result, nil
}
func (r *SQLRepository) PreparePropertyRepeatBooking(
	ctx context.Context,
	ownerID, propertyID, bookingID uint,
) (PropertyRepeatBookingPreparation, error) {
	var result PropertyRepeatBookingPreparation

	if ownerID == 0 || propertyID == 0 || bookingID == 0 {
		return result, ErrInvalidInput
	}

	err := r.db.QueryRowContext(ctx, `
        SELECT
            p.id,
            b.id,
            b.cleaner_id,
            COALESCE(p.cleaning_instructions, '')
        FROM property_profiles p
        JOIN users u ON u.id = p.owner_user_id
        JOIN bookings b ON b.property_id = p.id
        WHERE p.id = $1
          AND p.owner_user_id = $2
          AND p.company_id IS NULL
          AND p.is_active = TRUE
          AND (
              p.property_purpose = 'personal_cleaning'
              OR p.property_purpose IS NULL
          )
          AND u.role = 'client'
          AND u.account_family = 'household'
          AND u.account_status = 'active'
          AND b.id = $3
          AND b.client_id = $2
          AND b.hiring_company_id IS NULL
          AND b.cleaner_id > 0
          AND b.status IN ('completed', 'closed')
    `, propertyID, ownerID, bookingID).Scan(
		&result.PropertyID,
		&result.OriginalBookingID,
		&result.CleanerID,
		&result.CurrentCleaningInstructions,
	)

	if errors.Is(err, sql.ErrNoRows) {
		return result, ErrPropertyNotFound
	}

	if err != nil {
		return result, err
	}

	result.BookingRequestPath = fmt.Sprintf(
		"/repeat-bookings/bookings/%d/book-again",
		result.OriginalBookingID,
	)

	result.RequiresAvailabilityConfirmation = true

	return result, nil
}
