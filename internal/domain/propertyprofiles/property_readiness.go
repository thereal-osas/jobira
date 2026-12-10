package propertyprofiles

import (
	"context"
	"database/sql"
	"time"
)

type PropertyReadinessEntry struct {
	PropertyID              uint       `json:"property_id"`
	Name                    string     `json:"name"`
	PropertyType            string     `json:"property_type"`
	PropertyPurpose         string     `json:"property_purpose"`
	HasCleaningInstructions bool       `json:"has_cleaning_instructions"`
	PendingBookings         int        `json:"pending_bookings"`
	ConfirmedBookings       int        `json:"confirmed_bookings"`
	InProgressBookings      int        `json:"in_progress_bookings"`
	CompletedBookings       int        `json:"completed_bookings"`
	LastConfirmedCompletion *time.Time `json:"last_confirmed_completion,omitempty"`
	NextScheduledCleaning   *time.Time `json:"next_scheduled_cleaning,omitempty"`
	CleaningStatus          string     `json:"cleaning_status"`
}

type PropertyReadinessDashboard struct {
	OwnerID                          uint                     `json:"owner_id"`
	GeneratedAt                      time.Time                `json:"generated_at"`
	ActiveProperties                 int                      `json:"active_properties"`
	PropertiesWithCleaningInProgress int                      `json:"properties_with_cleaning_in_progress"`
	PropertiesWithScheduledCleaning  int                      `json:"properties_with_scheduled_cleaning"`
	PropertiesAwaitingConfirmation   int                      `json:"properties_awaiting_confirmation"`
	PropertiesWithoutActiveCleaning  int                      `json:"properties_without_active_cleaning"`
	Properties                       []PropertyReadinessEntry `json:"properties"`
}

func propertyCleaningStatus(
	entry PropertyReadinessEntry,
) string {
	switch {
	case entry.InProgressBookings > 0:
		return "cleaning_in_progress"
	case entry.ConfirmedBookings > 0:
		return "cleaning_scheduled"
	case entry.PendingBookings > 0:
		return "awaiting_confirmation"
	default:
		return "no_active_cleaning"
	}
}

func (d *PropertyReadinessDashboard) addProperty(
	entry PropertyReadinessEntry,
) {
	entry.CleaningStatus = propertyCleaningStatus(entry)

	d.ActiveProperties++

	switch entry.CleaningStatus {
	case "cleaning_in_progress":
		d.PropertiesWithCleaningInProgress++
	case "cleaning_scheduled":
		d.PropertiesWithScheduledCleaning++
	case "awaiting_confirmation":
		d.PropertiesAwaitingConfirmation++
	default:
		d.PropertiesWithoutActiveCleaning++
	}

	d.Properties = append(d.Properties, entry)
}

func authorizePropertyReadiness(
	ctx context.Context,
	tx *sql.Tx,
	ownerID uint,
) error {
	var allowed bool

	err := tx.QueryRowContext(ctx, `
        SELECT EXISTS (
            SELECT 1
            FROM users
            WHERE id = $1
              AND role = 'client'
              AND account_family = 'business_client'
              AND account_status = 'active'
        )
    `, ownerID).Scan(&allowed)

	if err != nil {
		return err
	}

	if !allowed {
		return ErrPropertyNotFound
	}

	return nil
}

func (r *SQLRepository) GetPropertyReadinessDashboard(
	ctx context.Context,
	ownerID uint,
) (PropertyReadinessDashboard, error) {
	result := PropertyReadinessDashboard{
		OwnerID:    ownerID,
		Properties: make([]PropertyReadinessEntry, 0),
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

	rows, err := tx.QueryContext(ctx, `
        SELECT
            p.id,
            p.name,
            p.property_type,
            COALESCE(p.property_purpose,''),
            LENGTH(BTRIM(COALESCE(p.cleaning_instructions,''))) > 0,

            COUNT(b.id) FILTER (
                WHERE b.status = 'pending'
            ),

            COUNT(b.id) FILTER (
                WHERE b.status = 'confirmed'
            ),

            COUNT(b.id) FILTER (
                WHERE b.status = 'in_progress'
            ),

            COUNT(b.id) FILTER (
                WHERE b.status IN ('completed','closed')
            ),

            MAX(COALESCE(b.closed_at,b.completed_at)) FILTER (
                WHERE b.status IN ('completed','closed')
                  AND b.client_confirmed_completion = TRUE
            ),

            MIN(b.scheduled_at) FILTER (
                WHERE b.status = 'confirmed'
                  AND b.scheduled_at >= transaction_timestamp()
            )

        FROM property_profiles p

        LEFT JOIN bookings b
          ON b.property_id = p.id
         AND b.client_id = p.owner_user_id
         AND b.hiring_company_id IS NULL

        WHERE p.owner_user_id = $1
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

        GROUP BY
            p.id,p.name,p.property_type,
            p.property_purpose,p.cleaning_instructions

        ORDER BY p.name,p.id
    `, ownerID)

	if err != nil {
		return result, err
	}

	defer rows.Close()

	for rows.Next() {
		var entry PropertyReadinessEntry

		err := rows.Scan(
			&entry.PropertyID,
			&entry.Name,
			&entry.PropertyType,
			&entry.PropertyPurpose,
			&entry.HasCleaningInstructions,
			&entry.PendingBookings,
			&entry.ConfirmedBookings,
			&entry.InProgressBookings,
			&entry.CompletedBookings,
			&entry.LastConfirmedCompletion,
			&entry.NextScheduledCleaning,
		)

		if err != nil {
			return result, err
		}

		if entry.LastConfirmedCompletion != nil {
			value := entry.LastConfirmedCompletion.UTC()
			entry.LastConfirmedCompletion = &value
		}

		if entry.NextScheduledCleaning != nil {
			value := entry.NextScheduledCleaning.UTC()
			entry.NextScheduledCleaning = &value
		}

		result.addProperty(entry)
	}

	if err := rows.Err(); err != nil {
		return result, err
	}

	if err := rows.Close(); err != nil {
		return result, err
	}

	if err := tx.Commit(); err != nil {
		return PropertyReadinessDashboard{}, err
	}

	return result, nil
}
