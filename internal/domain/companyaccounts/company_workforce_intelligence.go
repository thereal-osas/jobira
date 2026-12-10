package companyaccounts

import (
	"context"
	"database/sql"
	"errors"
)

type CompanyWorkforceMember struct {
	AttributedBookings       int64  `json:"attributed_bookings"`
	CompletedBookings        int64  `json:"completed_bookings"`
	ConfirmedCompletions     int64  `json:"confirmed_completions"`
	UpcomingBookings         int64  `json:"upcoming_bookings"`
	CancelledBookings        int64  `json:"cancelled_bookings"`
	ScheduledCleaningMinutes int64  `json:"scheduled_cleaning_minutes"`
	UserID                   uint   `json:"user_id"`
	FullName                 string `json:"full_name"`
	Role                     string `json:"role"`
}

type CompanyWorkforceDashboard struct {
	ActiveInternalCleaners int                      `json:"active_internal_cleaners"`
	ActiveAdministrators   int                      `json:"active_administrators"`
	ActiveWorkspaceOwners  int                      `json:"active_workspace_owners"`
	InternalSeatsUsed      int                      `json:"internal_seats_used"`
	CompanyID              uint                     `json:"company_id"`
	OwnerID                uint                     `json:"owner_id"`
	Name                   string                   `json:"name"`
	ActiveMembers          int                      `json:"active_members"`
	Members                []CompanyWorkforceMember `json:"members"`

	Currency             string `json:"currency"`
	TotalBookings        int64  `json:"total_bookings"`
	CompletedBookings    int64  `json:"completed_bookings"`
	ConfirmedCompletions int64  `json:"confirmed_completions"`
	UpcomingBookings     int64  `json:"upcoming_bookings"`
	CancelledBookings    int64  `json:"cancelled_bookings"`

	EstimatedFixedValuePence    int64 `json:"estimated_fixed_value_pence"`
	EstimatedHourlyValuePence   int64 `json:"estimated_hourly_value_pence"`
	EstimatedTotalValuePence    int64 `json:"estimated_total_value_pence"`
	EstimatedLast30DaysPence    int64 `json:"estimated_last_30_days_pence"`
	EstimatedUpcomingValuePence int64 `json:"estimated_upcoming_value_pence"`
	BookingsWithoutApprovedRate int64 `json:"bookings_without_approved_rate"`
	ScheduledCleaningMinutes    int64 `json:"scheduled_cleaning_minutes"`
	PaymentReceiptVerified      bool  `json:"payment_receipt_verified"`
}

func (r *SQLRepository) GetCompanyWorkforceDashboard(
	ctx context.Context,
	companyID, requesterID uint,
) (CompanyWorkforceDashboard, error) {
	result := CompanyWorkforceDashboard{
		Currency: "GBP",

		Members:                []CompanyWorkforceMember{},
		PaymentReceiptVerified: false,
	}

	if companyID == 0 || requesterID == 0 {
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
        SELECT c.id, c.owner_id, c.name
        FROM companies c
        JOIN users owner ON owner.id = c.owner_id
        JOIN company_members requester
          ON requester.company_id = c.id
         AND requester.user_id = $2
        JOIN users actor ON actor.id = requester.user_id
        WHERE c.id = $1
          AND c.account_type = 'company'
          AND owner.role = 'company'
          AND owner.account_family = 'company'
          AND owner.account_status = 'active'
          AND actor.account_status = 'active'
          AND actor.role = 'company'
          AND requester.status = 'active'
          AND actor.id = c.owner_id
          AND requester.role = 'owner'
          AND (
              (requester.role = 'owner' AND actor.id = c.owner_id)
              OR
              (requester.role = 'cleaner' AND actor.id <> c.owner_id)
          )
    `, companyID, requesterID).Scan(
		&result.CompanyID,
		&result.OwnerID,
		&result.Name,
	)

	if errors.Is(err, sql.ErrNoRows) {
		return result, ErrForbidden
	}
	if err != nil {
		return result, err
	}

	rows, err := tx.QueryContext(ctx, `
        SELECT u.id, u.full_name, cm.role
        FROM company_members cm
        JOIN users u ON u.id = cm.user_id
        WHERE cm.company_id = $1
          AND cm.status = 'active'
          AND u.account_status = 'active'
          AND (
              (cm.role = 'owner' AND u.role = 'company')
              OR
              (cm.role = 'cleaner' AND u.role = 'cleaner')
          )
          AND (
              (cm.role = 'owner' AND u.id = $2)
              OR
              (cm.role = 'cleaner' AND u.id <> $2)
          )
        ORDER BY
            CASE cm.role WHEN 'owner' THEN 0 ELSE 1 END,
            u.id
    `, companyID, result.OwnerID)

	if err != nil {
		return result, err
	}

	for rows.Next() {
		var partner CompanyWorkforceMember

		if err := rows.Scan(
			&partner.UserID,
			&partner.FullName,
			&partner.Role,
		); err != nil {
			rows.Close()
			return result, err
		}

		result.Members = append(result.Members, partner)
	}

	rowErr := rows.Err()
	rows.Close()

	if rowErr != nil {
		return result, rowErr
	}

	result.ActiveMembers = len(result.Members)

	for _, member := range result.Members {
		switch member.Role {
		case "owner":
			result.ActiveWorkspaceOwners++
		case "cleaner":
			result.ActiveInternalCleaners++
		}
	}

	err = tx.QueryRowContext(ctx, `
        SELECT
            COUNT(*) FILTER (
                WHERE cm.role = 'admin'
                  AND u.account_status = 'active'
            ),
            COUNT(*) FILTER (
                WHERE cm.role IN ('admin','cleaner')
            )
        FROM company_members cm
        JOIN users u ON u.id = cm.user_id
        WHERE cm.company_id = $1
          AND cm.status = 'active'
    `, companyID).Scan(
		&result.ActiveAdministrators,
		&result.InternalSeatsUsed,
	)

	if err != nil {
		return result, err
	}

	err = tx.QueryRowContext(ctx, `
        WITH booking_values AS (
            SELECT
                b.id,
                b.status,
                b.client_confirmed_completion,
                b.scheduled_at,
                COALESCE(b.closed_at, b.completed_at) AS finished_at,
                rate.rate_type,

                CASE
                    WHEN b.scheduled_end_at > b.scheduled_at
                    THEN FLOOR(
                        EXTRACT(EPOCH FROM (
                            b.scheduled_end_at - b.scheduled_at
                        )) / 60
                    )::bigint
                    ELSE 0
                END AS scheduled_minutes,

                CASE
                    WHEN rate.client_approved_at IS NULL
                      OR rate.cleaner_approved_at IS NULL
                      OR rate.currency <> 'GBP'
                      OR rate.amount_pence <= 0
                    THEN NULL

                    WHEN rate.rate_type = 'fixed'
                    THEN rate.amount_pence::bigint

                    WHEN rate.rate_type = 'hourly'
                      AND b.scheduled_end_at > b.scheduled_at
                    THEN ROUND(
                        rate.amount_pence::numeric *
                        EXTRACT(EPOCH FROM (
                            b.scheduled_end_at - b.scheduled_at
                        )) / 3600
                    )::bigint

                    ELSE NULL
                END AS estimated_value

            FROM bookings b

            LEFT JOIN LATERAL (
                SELECT
                    a.rate_type,
                    a.amount_pence,
                    a.currency,
                    a.client_approved_at,
                    a.cleaner_approved_at
                FROM booking_rate_agreements a
                WHERE a.booking_id = b.id
                ORDER BY a.version DESC, a.id DESC
                LIMIT 1
            ) rate ON true

            WHERE b.provider_company_id = $1
        )

        SELECT
            COUNT(*),

            COUNT(*) FILTER (
                WHERE status IN ('completed','closed')
            ),

            COUNT(*) FILTER (
                WHERE status IN ('completed','closed')
                  AND client_confirmed_completion = true
            ),

            COUNT(*) FILTER (
                WHERE status = 'confirmed'
                  AND scheduled_at >
                      (NOW() AT TIME ZONE 'UTC')
            ),

            COUNT(*) FILTER (
                WHERE status = 'cancelled'
            ),

            COALESCE(SUM(estimated_value) FILTER (
                WHERE status IN ('completed','closed')
                  AND client_confirmed_completion = true
                  AND rate_type = 'fixed'
            ), 0),

            COALESCE(SUM(estimated_value) FILTER (
                WHERE status IN ('completed','closed')
                  AND client_confirmed_completion = true
                  AND rate_type = 'hourly'
            ), 0),

            COALESCE(SUM(estimated_value) FILTER (
                WHERE status IN ('completed','closed')
                  AND client_confirmed_completion = true
            ), 0),

            COALESCE(SUM(estimated_value) FILTER (
                WHERE status IN ('completed','closed')
                  AND client_confirmed_completion = true
                  AND finished_at >=
                      (NOW() AT TIME ZONE 'UTC') - INTERVAL '30 days'
            ), 0),

            COALESCE(SUM(estimated_value) FILTER (
                WHERE status = 'confirmed'
                  AND scheduled_at >
                      (NOW() AT TIME ZONE 'UTC')
            ), 0),

            COUNT(*) FILTER (
                WHERE status IN ('completed','closed')
                  AND client_confirmed_completion = true
                  AND estimated_value IS NULL
            ),

            COALESCE(SUM(scheduled_minutes) FILTER (
                WHERE status IN ('completed','closed')
                  AND client_confirmed_completion = true
            ), 0)

        FROM booking_values
    `, companyID).Scan(
		&result.TotalBookings,
		&result.CompletedBookings,
		&result.ConfirmedCompletions,
		&result.UpcomingBookings,
		&result.CancelledBookings,
		&result.EstimatedFixedValuePence,
		&result.EstimatedHourlyValuePence,
		&result.EstimatedTotalValuePence,
		&result.EstimatedLast30DaysPence,
		&result.EstimatedUpcomingValuePence,
		&result.BookingsWithoutApprovedRate,
		&result.ScheduledCleaningMinutes,
	)

	if err != nil {
		return result, err
	}

	for i := range result.Members {
		member := &result.Members[i]

		err = tx.QueryRowContext(ctx, `
            SELECT
                COUNT(*),
                COUNT(*) FILTER (
                    WHERE status IN ('completed','closed')
                ),
                COUNT(*) FILTER (
                    WHERE status IN ('completed','closed')
                    AND client_confirmed_completion = true
                ),
                COUNT(*) FILTER (
                    WHERE status = 'confirmed'
                    AND scheduled_at >
                        (NOW() AT TIME ZONE 'UTC')
                ),
                COUNT(*) FILTER (
                    WHERE status = 'cancelled'
                ),
                COALESCE(SUM(
                    CASE
                        WHEN scheduled_end_at > scheduled_at
                        THEN FLOOR(EXTRACT(EPOCH FROM (
                            scheduled_end_at - scheduled_at
                        )) / 60)::bigint
                        ELSE 0
                    END
                ) FILTER (
                    WHERE status IN ('completed','closed')
                    AND client_confirmed_completion = true
                ), 0)
            FROM bookings
            WHERE provider_company_id = $1
              AND cleaner_id = $2
        `, companyID, member.UserID).Scan(
			&member.AttributedBookings,
			&member.CompletedBookings,
			&member.ConfirmedCompletions,
			&member.UpcomingBookings,
			&member.CancelledBookings,
			&member.ScheduledCleaningMinutes,
		)

		if err != nil {
			return result, err
		}
	}
	if err := tx.Commit(); err != nil {
		return result, err
	}

	return result, nil
}
