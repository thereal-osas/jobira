package profiles

import (
	"context"
	"database/sql"
	"errors"
)

type EarningsIntelligence struct {
	Currency string `json:"currency"`

	CompletedBookings int64 `json:"completed_bookings"`

	ConfirmedBookings int64 `json:"confirmed_bookings"`

	AgreedFixedValuePence int64 `json:"agreed_fixed_value_pence"`

	EstimatedHourlyValuePence int64 `json:"estimated_hourly_value_pence"`

	EstimatedTotalValuePence int64 `json:"estimated_total_value_pence"`

	EstimatedLast30DaysPence int64 `json:"estimated_last_30_days_pence"`

	ScheduledCleaningMinutes int64 `json:"scheduled_cleaning_minutes"`

	BookingsWithoutApprovedRate int64 `json:"bookings_without_approved_rate"`

	AverageEstimatedBookingValuePence int64 `json:"average_estimated_booking_value_pence"`

	UpcomingBookings int64 `json:"upcoming_bookings"`

	EstimatedUpcomingValuePence int64 `json:"estimated_upcoming_value_pence"`

	PaymentReceiptVerified bool `json:"payment_receipt_verified"`
}

func (r *PassportRepository) GetSoloEarningsIntelligence(
	ctx context.Context,
	ownerID uint,
) (EarningsIntelligence, error) {
	var result EarningsIntelligence

	if ownerID == 0 {
		return result, ErrPassportForbidden
	}

	tx, err := r.db.BeginTx(ctx, &sql.TxOptions{
		Isolation: sql.LevelRepeatableRead,
		ReadOnly:  true,
	})

	if err != nil {
		return result, err
	}
	defer tx.Rollback()

	var eligible bool

	err = tx.QueryRowContext(ctx, `
        SELECT
            role = 'cleaner'
            AND account_family = 'solo'
            AND account_status = 'active'
        FROM users
        WHERE id = $1
    `, ownerID).Scan(&eligible)

	if errors.Is(err, sql.ErrNoRows) {
		return result, ErrPassportForbidden
	}

	if err != nil {
		return result, err
	}

	if !eligible {
		return result, ErrPassportForbidden
	}

	err = tx.QueryRowContext(ctx, `
        WITH booking_values AS (
            SELECT
                b.id,
                b.status,
                b.client_confirmed_completion,
                b.scheduled_at,
                b.closed_at,
                b.completed_at,

                CASE
                    WHEN b.scheduled_end_at > b.scheduled_at
                    THEN FLOOR(EXTRACT(EPOCH FROM (
                        b.scheduled_end_at - b.scheduled_at
                    )) / 60)::bigint
                    ELSE 0
                END AS scheduled_minutes,

                a.rate_type,

                CASE
                    WHEN a.rate_type = 'fixed'
                    THEN a.amount_pence

                    WHEN a.rate_type = 'hourly'
                         AND b.scheduled_end_at > b.scheduled_at
                    THEN ROUND(
                        a.amount_pence::numeric *
                        EXTRACT(EPOCH FROM (
                            b.scheduled_end_at - b.scheduled_at
                        )) / 3600
                    )::bigint

                    ELSE NULL
                END AS estimated_value

            FROM bookings b

            LEFT JOIN LATERAL (
                SELECT
                    amount_pence,
                    rate_type,
                    currency,
                    client_approved_at,
                    cleaner_approved_at
                FROM booking_rate_agreements
                WHERE booking_id = b.id
                ORDER BY version DESC, id DESC
                LIMIT 1
            ) a ON (
                a.client_approved_at IS NOT NULL
                AND a.cleaner_approved_at IS NOT NULL
                AND a.currency = 'GBP'
                AND a.amount_pence > 0
            )

            WHERE b.cleaner_id = $1
              AND b.provider_company_id IS NULL
        ),

        completed AS (
            SELECT *
            FROM booking_values
            WHERE status IN ('completed', 'closed')
        ),

        confirmed AS (
            SELECT *
            FROM completed
            WHERE client_confirmed_completion = TRUE
        ),

        upcoming AS (
            SELECT *
            FROM booking_values
            WHERE status = 'confirmed'
              AND scheduled_at >= NOW()
        )

        SELECT
            (SELECT COUNT(*) FROM completed),

            (SELECT COUNT(*) FROM confirmed),

            COALESCE((
                SELECT SUM(estimated_value)
                FROM confirmed
                WHERE rate_type = 'fixed'
            ), 0),

            COALESCE((
                SELECT SUM(estimated_value)
                FROM confirmed
                WHERE rate_type = 'hourly'
            ), 0),

            COALESCE((
                SELECT SUM(estimated_value)
                FROM confirmed
            ), 0),

            COALESCE((
                SELECT SUM(estimated_value)
                FROM confirmed
                WHERE COALESCE(closed_at, completed_at)
                    >= (NOW() AT TIME ZONE 'UTC')
                       - INTERVAL '30 days'
            ), 0),

            COALESCE((
                SELECT SUM(scheduled_minutes)
                FROM confirmed
            ), 0),

            (
                SELECT COUNT(*)
                FROM confirmed
                WHERE estimated_value IS NULL
            ),

            COALESCE((
                SELECT ROUND(AVG(estimated_value))::bigint
                FROM confirmed
            ), 0),

            (SELECT COUNT(*) FROM upcoming),

            COALESCE((
                SELECT SUM(estimated_value)
                FROM upcoming
            ), 0)
    `, ownerID).Scan(
		&result.CompletedBookings,
		&result.ConfirmedBookings,
		&result.AgreedFixedValuePence,
		&result.EstimatedHourlyValuePence,
		&result.EstimatedTotalValuePence,
		&result.EstimatedLast30DaysPence,
		&result.ScheduledCleaningMinutes,
		&result.BookingsWithoutApprovedRate,
		&result.AverageEstimatedBookingValuePence,
		&result.UpcomingBookings,
		&result.EstimatedUpcomingValuePence,
	)

	if err != nil {
		return EarningsIntelligence{}, err
	}

	result.Currency = "GBP"
	result.PaymentReceiptVerified = false

	if err := tx.Commit(); err != nil {
		return EarningsIntelligence{}, err
	}

	return result, nil
}
