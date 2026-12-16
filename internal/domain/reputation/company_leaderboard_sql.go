package reputation

import (
	"context"
	"database/sql"
	"fmt"
)

type SQLCompanyLeaderboardRepository struct {
	db *sql.DB
}

func NewSQLCompanyLeaderboardRepository(
	db *sql.DB,
) *SQLCompanyLeaderboardRepository {
	return &SQLCompanyLeaderboardRepository{db: db}
}

func (r *SQLCompanyLeaderboardRepository) ListCompanyLeaderboard(
	ctx context.Context,
) ([]CompanyLeaderboardEntry, error) {
	return r.ListTeamLeaderboard(ctx, "company")
}

func (r *SQLCompanyLeaderboardRepository) ListTeamLeaderboard(
	ctx context.Context,
	accountType string,
) ([]CompanyLeaderboardEntry, error) {
	switch accountType {
	case "company", "duo", "small_team":
		// Supported team account types.
	default:
		return nil, fmt.Errorf(
			"unsupported leaderboard account type: %q",
			accountType,
		)
	}

	const query = `
WITH booking_stats AS (
	SELECT
		b.provider_company_id AS company_id,

		COUNT(*) FILTER (
			WHERE b.status IN ('completed', 'closed')
		)::int AS completed_jobs,

		COUNT(*) FILTER (
			WHERE b.status = 'cancelled'
			AND b.cancelled_by = b.cleaner_id
		)::int AS cleaner_cancellations,

		COUNT(*) FILTER (
			WHERE b.status = 'closed'
			AND b.client_rating BETWEEN 1 AND 5
		)::int AS total_reviews,

		COALESCE(
			ROUND(
				AVG(b.client_rating) FILTER (
					WHERE b.status = 'closed'
					AND b.client_rating BETWEEN 1 AND 5
				)::numeric,
				2
			),
			0
		)::float8 AS average_rating,

		COALESCE(
			ROUND(
				100.0 * COUNT(*) FILTER (
					WHERE b.status = 'closed'
					AND b.client_would_hire_again = true
				)
				/
				NULLIF(
					COUNT(*) FILTER (
						WHERE b.status = 'closed'
						AND b.client_would_hire_again IS NOT NULL
					),
					0
				)
			),
			0
		)::int AS recommendation_percentage

	FROM bookings b
	WHERE b.provider_company_id IS NOT NULL
	GROUP BY b.provider_company_id
),

repeat_clients AS (
	SELECT
		company_id,
		COUNT(*)::int AS repeat_clients
	FROM (
		SELECT
			b.provider_company_id AS company_id,
			b.client_id
		FROM bookings b
		WHERE b.provider_company_id IS NOT NULL
		  AND b.status IN ('completed', 'closed')
		GROUP BY
			b.provider_company_id,
			b.client_id
		HAVING COUNT(*) > 1
	) repeats
	GROUP BY company_id
)

SELECT
        c.id,
        (
            COALESCE((
                SELECT xb.total_xp
                FROM xp_balances xb
                WHERE xb.actor_type = 'company'
                  AND xb.actor_id = c.id
            ), 0)
            +
            COALESCE((
                SELECT SUM(q.points_awarded)
                FROM commercial_referral_qualifications q
                WHERE q.referrer_id = c.owner_id
                  AND q.revoked_at IS NULL
            ), 0)
            +
            COALESCE((
                SELECT hx.total_xp
                FROM passport_historical_xp hx
                WHERE hx.user_id = c.owner_id
                AND c.id = (
                    SELECT MIN(pc.id)
                    FROM companies pc
                    WHERE pc.owner_id = c.owner_id
                      AND pc.account_type = 'company'
                )
            ), 0)
        )::bigint,
        COALESCE((
            SELECT SUM(q.points_awarded)
            FROM commercial_referral_qualifications q
            WHERE q.referrer_id = c.owner_id
              AND q.revoked_at IS NULL
        ), 0)::bigint,
        c.name,
        bs.completed_jobs,
	bs.cleaner_cancellations,
	bs.total_reviews,
	bs.average_rating,
	COALESCE(rc.repeat_clients, 0),
	bs.recommendation_percentage

FROM booking_stats bs

JOIN companies c
	ON c.id = bs.company_id
	AND c.account_type = $1

LEFT JOIN repeat_clients rc
	ON rc.company_id = bs.company_id

WHERE EXISTS (
    SELECT 1
    FROM users owner
    WHERE owner.id = c.owner_id
      AND owner.account_status = 'active'
)
AND EXISTS (
    SELECT 1
    FROM user_subscriptions us
	JOIN subscription_plans sp
		ON sp.id = us.plan_id
	WHERE us.user_id = c.owner_id
	  AND us.status = 'active'
	  AND us.current_period_end > (NOW() AT TIME ZONE 'UTC')
	  AND (us.cancel_at IS NULL OR us.cancel_at > (NOW() AT TIME ZONE 'UTC'))
	  AND sp.plan_type = $1
)

ORDER BY c.id ASC
`

	rows, err := r.db.QueryContext(ctx, query, accountType)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	entries := make([]CompanyLeaderboardEntry, 0)

	for rows.Next() {
		var entry CompanyLeaderboardEntry

		err := rows.Scan(
			&entry.CompanyID,
			&entry.LifetimeXP,
			&entry.ReferralPoints,
			&entry.CompanyName,
			&entry.CompletedJobs,
			&entry.CleanerCancellations,
			&entry.TotalReviews,
			&entry.AverageRating,
			&entry.RepeatClients,
			&entry.RecommendationPercentage,
		)
		if err != nil {
			return nil, err
		}

		entries = append(entries, entry)
	}

	if err := rows.Err(); err != nil {
		return nil, err
	}

	return entries, nil
}
