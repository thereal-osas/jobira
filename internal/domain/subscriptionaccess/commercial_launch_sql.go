package subscriptionaccess

import (
	"context"
	"database/sql"
	"errors"
	"time"

	"github.com/rodrigueghenda/jobira/internal/domain/commercialpolicy"
)

func commercialLaunchAllowanceAllowed(
	role string,
	family string,
	accountStatus string,
	enabled bool,
	started time.Time,
	now time.Time,
	standardAvailable bool,
	paid bool,
	posting bool,
) bool {
	phase := commercialpolicy.ResolvePromotionalPhase(
		enabled,
		started,
		now,
	)

	access := commercialpolicy.ResolvePromotionalStandardAccess(
		role,
		family,
		accountStatus,
		phase,
		standardAvailable,
		paid,
	)

	if !access.Granted {
		return false
	}

	if posting {
		return access.UnlimitedJobPosting
	}

	return access.UnlimitedApplications
}

func (r *SQLRepository) commercialLaunchAllowance(
	ctx context.Context,
	userID uint,
	posting bool,
) (bool, error) {
	if userID == 0 {
		return false, nil
	}

	var role, family, accountStatus string
	var enabled, standardAvailable, paid bool
	var started sql.NullTime
	var now time.Time

	err := r.db.QueryRowContext(ctx, `
        SELECT
            u.role,
            COALESCE(u.account_family, ''),
            u.account_status,
            COALESCE(pas.launch_grace_enabled, FALSE),
            pas.launch_grace_started_at,
            NOW() AT TIME ZONE 'UTC',
            EXISTS (
                SELECT 1
                FROM subscription_plans sp
                WHERE sp.plan_type = u.account_family
                  AND sp.role_type = u.role
                  AND sp.subscription_tier = 'standard'
                  AND sp.billing_interval = 'monthly'
                  AND sp.is_active = TRUE
            ),
            EXISTS (
                SELECT 1
                FROM user_subscriptions us
                JOIN subscription_plans sp
                  ON sp.id = us.plan_id
                WHERE us.user_id = u.id
                  AND sp.plan_type = u.account_family
                  AND sp.role_type = u.role
                  AND us.status = 'active'
                  AND us.current_period_end >
                      (NOW() AT TIME ZONE 'UTC')
                  AND (
                      us.cancel_at IS NULL
                      OR us.cancel_at >
                          (NOW() AT TIME ZONE 'UTC')
                  )
            )
        FROM users u
        CROSS JOIN LATERAL (
            SELECT
                launch_grace_enabled,
                launch_grace_started_at
            FROM platform_access_settings
            ORDER BY id DESC
            LIMIT 1
        ) pas
        WHERE u.id = $1
    `, userID).Scan(
		&role,
		&family,
		&accountStatus,
		&enabled,
		&started,
		&now,
		&standardAvailable,
		&paid,
	)

	if errors.Is(err, sql.ErrNoRows) {
		return false, nil
	}

	if err != nil {
		return false, err
	}

	if !started.Valid {
		return false, nil
	}

	return commercialLaunchAllowanceAllowed(
		role,
		family,
		accountStatus,
		enabled,
		started.Time,
		now,
		standardAvailable,
		paid,
		posting,
	), nil
}
