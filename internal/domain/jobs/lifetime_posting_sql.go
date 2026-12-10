package jobs

import (
	"context"
	"database/sql"

	accessdomain "github.com/rodrigueghenda/jobira/internal/domain/subscriptionaccess"
)

func transactionalPostingAllowance(
	ctx context.Context,
	tx *sql.Tx,
	job *Job,
) (uint, bool, bool, error) {
	if ctx == nil || tx == nil || job == nil || job.ClientID == 0 {
		return 0, false, false, ErrInvalidInput
	}

	allowanceUserID := job.ClientID

	// Workspace authorisation must already have succeeded
	// within this same transaction.
	if job.CompanyID != nil {
		err := tx.QueryRowContext(ctx, `
            SELECT owner_id
            FROM companies
            WHERE id = $1
            FOR SHARE
        `, *job.CompanyID).Scan(&allowanceUserID)

		if err != nil {
			return 0, false, false, err
		}
	}

	if allowanceUserID == 0 {
		return 0, false, false, ErrForbidden
	}

	repo := accessdomain.NewTransactionalSQLRepository(tx)

	if err := repo.EnsureUserUsage(ctx, allowanceUserID); err != nil {
		return 0, false, false, err
	}

	var lockedUserID uint

	err := tx.QueryRowContext(ctx, `
        SELECT user_id
        FROM user_usage
        WHERE user_id = $1
        FOR UPDATE
    `, allowanceUserID).Scan(&lockedUserID)

	if err != nil {
		return 0, false, false, err
	}

	if err := repo.EnsureDailyAccess(ctx, allowanceUserID); err != nil {
		return 0, false, false, err
	}

	err = tx.QueryRowContext(ctx, `
        SELECT user_id
        FROM user_daily_access
        WHERE user_id = $1
          AND access_date = CURRENT_DATE
        FOR UPDATE
    `, allowanceUserID).Scan(&lockedUserID)

	if err != nil {
		return 0, false, false, err
	}

	// Stabilise existing subscription evidence while deciding
	// whether the publication consumes a free allowance.
	var planID sql.NullInt64

	err = tx.QueryRowContext(ctx, `
    SELECT plan_id
    FROM user_subscriptions
    WHERE user_id = $1
    FOR SHARE
`, allowanceUserID).Scan(&planID)

	if err != nil && err != sql.ErrNoRows {
		return 0, false, false, err
	}

	if err == nil && planID.Valid {
		var lockedPlanID int64

		err = tx.QueryRowContext(ctx, `
        SELECT id
        FROM subscription_plans
        WHERE id = $1
        FOR SHARE
    `, planID.Int64).Scan(&lockedPlanID)

		if err != nil {
			return 0, false, false, err
		}
	}

	status, err := repo.GetClientAccessStatus(
		ctx, allowanceUserID,
	)

	if err != nil {
		return 0, false, false, err
	}

	if status == nil {
		return 0, false, false, ErrInvalidInput
	}

	if !status.CanPostJob {
		return allowanceUserID, false, false, nil
	}

	consumeFree := accessdomain.ConsumesLifetimeAllowance(
		status.Premium,
		false,
		status.LaunchGraceActive,
		false,
	)

	if consumeFree &&
		!accessdomain.LifetimeAllowanceAvailable(
			status.FreeJobPostsUsed,
			status.FreeJobPostLimit,
		) {
		return allowanceUserID, false, false, nil
	}

	return allowanceUserID, true, consumeFree, nil
}

func (r *SQLRepository) EnforcesTransactionalPostingAllowance() bool {
	return true
}
