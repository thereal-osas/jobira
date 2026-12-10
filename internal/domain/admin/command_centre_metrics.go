package admin

import (
	"context"
	"database/sql"
)

type CommandCentreRevenue struct {
	Currency                                string  `json:"currency"`
	RecordedSubscriptionPaymentsPence       int64   `json:"recorded_subscription_payments_pence"`
	RecordedSubscriptionPayments30DaysPence int64   `json:"recorded_subscription_payments_30_days_pence"`
	ReversedSubscriptionPaymentsPence       int64   `json:"reversed_subscription_payments_pence"`
	RecordedPaidPostingPence                int64   `json:"recorded_paid_posting_pence"`
	ActivePaidSubscriptions                 int64   `json:"active_paid_subscriptions"`
	StandardSubscriptions                   int64   `json:"standard_subscriptions"`
	PremiumSubscriptions                    int64   `json:"premium_subscriptions"`
	AccountsWithRecordedPayment             int64   `json:"accounts_with_recorded_payment"`
	EligibleAccounts                        int64   `json:"eligible_accounts"`
	RecordedPaymentConversionPercent        float64 `json:"recorded_payment_conversion_percent"`
}

type CommandCentreActivity struct {
	JobsByStatus               map[string]int64 `json:"jobs_by_status"`
	ApplicationsByStatus       map[string]int64 `json:"applications_by_status"`
	BookingsByStatus           map[string]int64 `json:"bookings_by_status"`
	JobsLast30Days             int64            `json:"jobs_last_30_days"`
	ApplicationsLast30Days     int64            `json:"applications_last_30_days"`
	BookingsLast30Days         int64            `json:"bookings_last_30_days"`
	ClientConfirmedCompletions int64            `json:"client_confirmed_completions"`
}

type CommandCentreModeration struct {
	VerificationsByStatus  map[string]int64 `json:"verifications_by_status"`
	MediaByStatus          map[string]int64 `json:"media_by_status"`
	ReportsByStatus        map[string]int64 `json:"reports_by_status"`
	CleanerReportsByStatus map[string]int64 `json:"cleaner_reports_by_status"`
}

const commandCentreRevenueSQL = `
WITH payments AS (
    SELECT
        p.user_id,
        p.amount_paid_pence,
        p.paid_at,
        (
            p.fully_refunded OR p.dispute_lost
            OR COALESCE(r.fully_refunded, false)
            OR COALESCE(r.dispute_lost, false)
        ) AS reversed
    FROM commercial_subscription_payments p
    LEFT JOIN commercial_payment_reversals r
        ON r.stripe_invoice_id = p.stripe_invoice_id
    WHERE p.currency = 'gbp'
),
eligible AS (
    SELECT id, role, account_family
    FROM users
    WHERE account_family IN (
        'solo', 'duo', 'small_team', 'company',
        'recruiter', 'household', 'business_client'
    )
    AND role <> 'admin'
),
subscriptions AS (
    SELECT us.user_id, sp.subscription_tier
    FROM user_subscriptions us
    JOIN subscription_plans sp ON sp.id = us.plan_id
    JOIN eligible e ON e.id = us.user_id
    JOIN users u ON u.id = us.user_id
    WHERE us.status = 'active'
    AND u.account_status = 'active'
    AND us.current_period_end > NOW() AT TIME ZONE 'UTC'
    AND (
        us.cancel_at IS NULL
        OR us.cancel_at > NOW() AT TIME ZONE 'UTC'
    )
    AND sp.price_pence > 0
    AND sp.role_type = e.role
    AND sp.plan_type = e.account_family
    AND sp.subscription_tier IN ('standard', 'premium')
)
SELECT
    COALESCE((
        SELECT SUM(amount_paid_pence)
        FROM payments WHERE NOT reversed
    ), 0)::bigint,
    COALESCE((
        SELECT SUM(amount_paid_pence)
        FROM payments
        WHERE NOT reversed
        AND paid_at >= NOW() - INTERVAL '30 days'
        AND paid_at <= NOW()
    ), 0)::bigint,
    COALESCE((
        SELECT SUM(amount_paid_pence)
        FROM payments WHERE reversed
    ), 0)::bigint,
    COALESCE((
        SELECT SUM(amount_pence)
        FROM job_posting_payments
        WHERE status = 'paid'
        AND LOWER(currency) = 'gbp'
    ), 0)::bigint,
    (SELECT COUNT(*) FROM subscriptions),
    (SELECT COUNT(*) FROM subscriptions
        WHERE subscription_tier = 'standard'),
    (SELECT COUNT(*) FROM subscriptions
        WHERE subscription_tier = 'premium'),
    (
        SELECT COUNT(DISTINCT p.user_id)
        FROM payments p
        JOIN eligible e ON e.id = p.user_id
        WHERE NOT p.reversed
    ),
    (SELECT COUNT(*) FROM eligible)
`

const commandCentreActivitySQL = `
SELECT
    (
        SELECT COUNT(*) FROM jobs
        WHERE created_at BETWEEN
            $1::timestamp - INTERVAL '30 days'
            AND $1::timestamp
    ),
    (
        SELECT COUNT(*) FROM applications
        WHERE created_at BETWEEN
            $1::timestamp - INTERVAL '30 days'
            AND $1::timestamp
    ),
    (
        SELECT COUNT(*) FROM bookings
        WHERE created_at BETWEEN
            $1::timestamp - INTERVAL '30 days'
            AND $1::timestamp
    ),
    (
        SELECT COUNT(*) FROM bookings
        WHERE status = 'closed'
        AND client_confirmed_completion = true
    )
`

func commandCentreStatusCounts(
	ctx context.Context,
	tx *sql.Tx,
	query string,
) (map[string]int64, error) {
	result := make(map[string]int64)

	rows, err := tx.QueryContext(ctx, query)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	for rows.Next() {
		var status string
		var count int64

		if err := rows.Scan(&status, &count); err != nil {
			return nil, err
		}

		result[status] = count
	}

	if err := rows.Err(); err != nil {
		return nil, err
	}

	return result, nil
}

func populateCommandCentreMetrics(
	ctx context.Context,
	tx *sql.Tx,
	asOf string,
	result *CommandCentreOverview,
) error {
	revenue := &result.Revenue
	revenue.Currency = "GBP"

	if err := tx.QueryRowContext(
		ctx, commandCentreRevenueSQL,
	).Scan(
		&revenue.RecordedSubscriptionPaymentsPence,
		&revenue.RecordedSubscriptionPayments30DaysPence,
		&revenue.ReversedSubscriptionPaymentsPence,
		&revenue.RecordedPaidPostingPence,
		&revenue.ActivePaidSubscriptions,
		&revenue.StandardSubscriptions,
		&revenue.PremiumSubscriptions,
		&revenue.AccountsWithRecordedPayment,
		&revenue.EligibleAccounts,
	); err != nil {
		return err
	}

	if revenue.EligibleAccounts > 0 {
		revenue.RecordedPaymentConversionPercent =
			float64(revenue.AccountsWithRecordedPayment) *
				100 / float64(revenue.EligibleAccounts)
	}

	activity := &result.Activity

	if err := tx.QueryRowContext(
		ctx, commandCentreActivitySQL, asOf,
	).Scan(
		&activity.JobsLast30Days,
		&activity.ApplicationsLast30Days,
		&activity.BookingsLast30Days,
		&activity.ClientConfirmedCompletions,
	); err != nil {
		return err
	}

	groups := []struct {
		target *map[string]int64
		query  string
	}{
		{
			&activity.JobsByStatus,
			`SELECT status, COUNT(*) FROM jobs GROUP BY status`,
		},
		{
			&activity.ApplicationsByStatus,
			`SELECT status, COUNT(*) FROM applications GROUP BY status`,
		},
		{
			&activity.BookingsByStatus,
			`SELECT status, COUNT(*) FROM bookings GROUP BY status`,
		},
		{
			&result.Moderation.VerificationsByStatus,
			`SELECT status, COUNT(*) FROM verification_requests GROUP BY status`,
		},
		{
			&result.Moderation.MediaByStatus,
			`SELECT moderation_status, COUNT(*) FROM profile_media GROUP BY moderation_status`,
		},
		{
			&result.Moderation.ReportsByStatus,
			`SELECT status, COUNT(*) FROM reports GROUP BY status`,
		},
		{
			&result.Moderation.CleanerReportsByStatus,
			`SELECT status, COUNT(*) FROM cleaner_reports GROUP BY status`,
		},
	}

	for _, group := range groups {
		counts, err := commandCentreStatusCounts(
			ctx, tx, group.query,
		)
		if err != nil {
			return err
		}

		*group.target = counts
	}

	return nil
}
