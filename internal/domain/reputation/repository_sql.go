package reputation

import (
	"context"
	"database/sql"
	"errors"
	"time"

	"github.com/rodrigueghenda/jobira/internal/domain/geolocation"
)

type SQLRepository struct {
	db *sql.DB
}

func NewSQLRepository(db *sql.DB) *SQLRepository {
	return &SQLRepository{db: db}
}

func (r *SQLRepository) EnsureCleaner(ctx context.Context, cleanerID uint) error {
	query := `
		INSERT INTO cleaner_reputation (
			cleaner_id,
			created_at,
			updated_at
		)
		VALUES ($1, $2, $2)
		ON CONFLICT (cleaner_id)
		DO NOTHING
	`

	_, err := r.db.ExecContext(ctx, query, cleanerID, time.Now())
	return err
}

func (r *SQLRepository) Refresh(
	ctx context.Context,
	cleanerID uint,
) error {
	if err := r.EnsureCleaner(
		ctx,
		cleanerID,
	); err != nil {
		return err
	}

	query := `
		WITH review_stats AS (
			SELECT
				COALESCE(
					ROUND(AVG(rv.rating)::numeric, 2),
					0
				) AS average_rating,
				COUNT(*)::int AS total_reviews
			FROM reviews rv
			WHERE rv.cleaner_id = $1
		),

		booking_stats AS (
			SELECT
				COUNT(*) FILTER (
					WHERE b.status IN (
						'completed',
						'closed',
						'cancelled'
					)
				)::int AS total_bookings,

				COUNT(*) FILTER (
					WHERE b.status IN (
						'completed',
						'closed'
					)
				)::int AS completed_jobs,

				COUNT(*) FILTER (
					WHERE b.status = 'cancelled'
					AND b.cancelled_by = b.cleaner_id
				)::int AS cleaner_cancellations,

                                COUNT(*) FILTER (
                                        WHERE b.no_show_status = 'confirmed'
                                )::int AS confirmed_no_shows,

				COUNT(*) FILTER (
					WHERE b.status = 'closed'
					AND b.client_would_hire_again = true
				)::int AS would_hire_again_count,

				CASE
					WHEN COUNT(*) FILTER (
						WHERE b.status = 'closed'
						AND b.client_would_hire_again IS NOT NULL
					) = 0
					THEN 0

					ELSE ROUND(
						COUNT(*) FILTER (
							WHERE b.status = 'closed'
							AND b.client_would_hire_again = true
						)::numeric
						/
						COUNT(*) FILTER (
							WHERE b.status = 'closed'
							AND b.client_would_hire_again IS NOT NULL
						)::numeric
						* 100
					)::int
				END AS recommendation_percentage

			FROM bookings b
			WHERE b.cleaner_id = $1
		),

		repeat_stats AS (
			SELECT
				COUNT(*)::int AS repeat_clients
			FROM (
				SELECT b.client_id
				FROM bookings b
				WHERE b.cleaner_id = $1
				AND b.status IN (
					'completed',
					'closed'
				)
				GROUP BY b.client_id
				HAVING COUNT(*) > 1
			) repeated_clients
		),

		ordered_messages AS (
			SELECT
				m.sender_id,
				m.created_at,
				c.client_id,
				c.cleaner_id,

				LEAD(m.sender_id) OVER (
					PARTITION BY m.conversation_id
					ORDER BY
						m.created_at ASC,
						m.id ASC
				) AS next_sender_id,

				LEAD(m.created_at) OVER (
					PARTITION BY m.conversation_id
					ORDER BY
						m.created_at ASC,
						m.id ASC
				) AS next_created_at

			FROM messages m

			INNER JOIN conversations c
				ON c.id = m.conversation_id

			WHERE c.cleaner_id = $1
			AND m.message_type <> 'system'
		),

		response_stats AS (
			SELECT
				COUNT(*) FILTER (
					WHERE sender_id = client_id
					AND (
						next_sender_id IS NULL
						OR next_sender_id <> client_id
					)
				)::int AS eligible_response_messages,

				COUNT(*) FILTER (
					WHERE sender_id = client_id
					AND next_sender_id = cleaner_id
				)::int AS responded_messages,

				COALESCE(
					ROUND(
						AVG(
							EXTRACT(
								EPOCH FROM (
									next_created_at -
									created_at
								)
							) / 60.0
						) FILTER (
							WHERE sender_id = client_id
							AND next_sender_id = cleaner_id
						)
					)::int,
					0
				) AS average_response_minutes

			FROM ordered_messages
		)

		UPDATE cleaner_reputation
		SET
			average_rating =
				review_stats.average_rating,

			total_reviews =
				review_stats.total_reviews,

			completed_jobs =
				booking_stats.completed_jobs,

			repeat_clients =
				repeat_stats.repeat_clients,

			would_hire_again_count =
				booking_stats.would_hire_again_count,

			recommendation_percentage =
				booking_stats.recommendation_percentage,

			total_bookings =
				booking_stats.total_bookings,

			cleaner_cancellations =
				booking_stats.cleaner_cancellations,

			confirmed_no_shows =
                            booking_stats.confirmed_no_shows,

                    eligible_response_messages =
				response_stats.eligible_response_messages,

			responded_messages =
				response_stats.responded_messages,

			average_response_minutes =
				response_stats.average_response_minutes,

			updated_at = $2

		FROM
			review_stats,
			booking_stats,
			repeat_stats,
			response_stats

		WHERE cleaner_reputation.cleaner_id = $1
	`

	_, err := r.db.ExecContext(
		ctx,
		query,
		cleanerID,
		time.Now(),
	)

	return err
}

func (r *SQLRepository) GetByCleanerID(
	ctx context.Context,
	cleanerID uint,
) (*CleanerReputation, error) {
	query := `
		SELECT
			cr.cleaner_id,
			COALESCE(cp.is_verified, FALSE),
			cr.average_rating,
			cr.total_reviews,
			cr.completed_jobs,
			cr.repeat_clients,
			cr.would_hire_again_count,
			cr.recommendation_percentage,

			cr.total_bookings,
			cr.cleaner_cancellations,
                        cr.confirmed_no_shows,

			cr.eligible_response_messages,
			cr.responded_messages,
			cr.average_response_minutes,

			cr.badge,
			cr.created_at,
			cr.updated_at

		FROM cleaner_reputation cr
		LEFT JOIN cleaner_profiles cp
			ON cp.user_id = cr.cleaner_id
		WHERE cr.cleaner_id = $1
		LIMIT 1
	`

	var reputation CleanerReputation

	err := r.db.QueryRowContext(
		ctx,
		query,
		cleanerID,
	).Scan(
		&reputation.CleanerID,
		&reputation.IsVerified,
		&reputation.AverageRating,
		&reputation.TotalReviews,
		&reputation.CompletedJobs,
		&reputation.RepeatClients,
		&reputation.WouldHireAgainCount,
		&reputation.RecommendationPercentage,

		&reputation.TotalBookings,
		&reputation.CleanerCancellations,
		&reputation.ConfirmedNoShows,

		&reputation.EligibleResponseMessages,
		&reputation.RespondedMessages,
		&reputation.AverageResponseMinutes,

		&reputation.Badge,
		&reputation.CreatedAt,
		&reputation.UpdatedAt,
	)

	if errors.Is(
		err,
		sql.ErrNoRows,
	) {
		return nil, ErrReputationNotFound
	}

	if err != nil {
		return nil, err
	}

	return &reputation, nil
}

func (r *SQLRepository) UpdateBadge(ctx context.Context, cleanerID uint, badge string) error {
	query := `
		UPDATE cleaner_reputation
		SET
			badge = $1,
			updated_at = $2
		WHERE cleaner_id = $3
	`

	_, err := r.db.ExecContext(ctx, query, badge, time.Now(), cleanerID)

	return err
}

func (r *SQLRepository) ListLeaderboard(
	ctx context.Context,
	filters LeaderboardFilters,
) ([]LeaderboardEntry, error) {
	query := `
		SELECT
        cr.cleaner_id,
        (
            COALESCE((
                SELECT xb.total_xp
                FROM xp_balances xb
                WHERE xb.actor_type = 'cleaner'
                  AND xb.actor_id = cr.cleaner_id
            ), 0)
            +
            COALESCE((
                SELECT SUM(q.points_awarded)
                FROM commercial_referral_qualifications q
                WHERE q.referrer_id = cr.cleaner_id
                  AND q.revoked_at IS NULL
            ), 0)
            +
            COALESCE((
                SELECT hx.total_xp
                FROM passport_historical_xp hx
                WHERE hx.user_id = cr.cleaner_id
            ), 0)
        )::bigint,
        COALESCE((
                            SELECT SUM(q.points_awarded)
                            FROM commercial_referral_qualifications q
                            WHERE q.referrer_id = cr.cleaner_id
                              AND q.revoked_at IS NULL
                        ), 0)::bigint,
                        u.full_name,

			COALESCE(cp.location, ''),
			COALESCE(cp.country, ''),
			COALESCE(cp.city, ''),
			COALESCE(cp.region, ''),
			COALESCE(cp.postcode_area, ''),

			COALESCE(cp.is_verified, FALSE),
			COALESCE(cp.verification_status, 'pending'),

			c.id,
			c.name,
			cm.role,

			cr.average_rating,
			cr.total_reviews,
			cr.completed_jobs,
			cr.repeat_clients,
			cr.would_hire_again_count,
			cr.recommendation_percentage,

			cr.total_bookings,
			cr.cleaner_cancellations,

			cr.confirmed_no_shows,
                        cr.eligible_response_messages,
			cr.responded_messages,
			cr.average_response_minutes,

			cr.badge,
			cr.created_at,
			cr.updated_at

		FROM cleaner_reputation cr

		INNER JOIN users u
			ON u.id = cr.cleaner_id

		LEFT JOIN cleaner_profiles cp
			ON cp.user_id = cr.cleaner_id

		LEFT JOIN LATERAL (
			SELECT
				member.company_id,
				member.role
			FROM company_members member
			WHERE member.user_id = cr.cleaner_id
			AND member.status = 'active'
    AND EXISTS (
        SELECT 1
        FROM companies membership_company
        JOIN users membership_owner
          ON membership_owner.id = membership_company.owner_id
        WHERE membership_company.id = member.company_id
          AND membership_owner.account_status = 'active'
    )
			ORDER BY member.created_at DESC
			LIMIT 1
		) cm
			ON TRUE

		LEFT JOIN companies c
			ON c.id = cm.company_id

		WHERE u.account_status = 'active' AND (
                        $1 = ''
			OR u.full_name ILIKE '%' || $1 || '%'
			OR COALESCE(c.name, '') ILIKE '%' || $1 || '%'
		)

		AND (
			$2 = ''
			OR cp.location ILIKE '%' || $2 || '%'
			OR cp.city ILIKE '%' || $2 || '%'
			OR cp.region ILIKE '%' || $2 || '%'
			OR cp.postcode_area ILIKE '%' || $2 || '%'
		)

		AND (
        $3::boolean IS NULL
        OR COALESCE(cp.is_verified, FALSE) = $3
)

AND (
        $4 = ''
        OR (
                $4 = 'solo'
                AND EXISTS (
                        SELECT 1
                        FROM user_subscriptions us
                        INNER JOIN subscription_plans sp
                                ON sp.id = us.plan_id
                        WHERE us.user_id = cr.cleaner_id
                          AND us.status = 'active'
                          AND us.current_period_end > (NOW() AT TIME ZONE 'UTC')
                          AND (us.cancel_at IS NULL OR us.cancel_at > (NOW() AT TIME ZONE 'UTC'))
                          AND sp.plan_type = 'solo'
                )
        )
)

ORDER BY cr.cleaner_id ASC
	`

	rows, err := r.db.QueryContext(
		ctx,
		query,
		filters.Search,
		filters.Location,
		filters.Verified,
		filters.AccountType,
	)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	entries := make(
		[]LeaderboardEntry,
		0,
	)

	for rows.Next() {
		var entry LeaderboardEntry

		if err := rows.Scan(
			&entry.CleanerID,
			&entry.LifetimeXP,
			&entry.ReferralPoints,
			&entry.FullName,

			&entry.Location,
			&entry.Country,
			&entry.City,
			&entry.Region,
			&entry.PostcodeArea,

			&entry.IsVerified,
			&entry.VerificationStatus,

			&entry.CompanyID,
			&entry.CompanyName,
			&entry.CompanyRole,

			&entry.AverageRating,
			&entry.TotalReviews,
			&entry.CompletedJobs,
			&entry.RepeatClients,
			&entry.WouldHireAgainCount,
			&entry.RecommendationPercentage,

			&entry.TotalBookings,
			&entry.CleanerCancellations,

			&entry.ConfirmedNoShows,
			&entry.EligibleResponseMessages,
			&entry.RespondedMessages,
			&entry.AverageResponseMinutes,

			&entry.Badge,
			&entry.CreatedAt,
			&entry.UpdatedAt,
		); err != nil {
			return nil, err
		}

		entry.Location = geolocation.PublicPlace(entry.Location)
		entry.PostcodeArea = geolocation.PublicPlace(entry.PostcodeArea)

		entries = append(
			entries,
			entry,
		)
	}

	if err := rows.Err(); err != nil {
		return nil, err
	}

	return entries, nil
}
