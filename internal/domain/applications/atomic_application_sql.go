package applications

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"github.com/rodrigueghenda/jobira/internal/domain/subscriptionaccess"
	"strings"
	"time"
)

type transactionalApplicationAccessCheck func(
	context.Context,
	*sql.Tx,
	uint,
) error

func (r *SQLRepository) CreateWithApplicationUsage(
	ctx context.Context,
	application *Application,
	checkAccess transactionalApplicationAccessCheck,
) error {
	if application == nil ||
		application.JobID == 0 ||
		application.CleanerID == 0 ||
		strings.TrimSpace(application.CoverMessage) == "" ||
		application.ProposedRate < 0 ||
		checkAccess == nil {
		return ErrInvalidInput
	}

	if err := ctx.Err(); err != nil {
		return err
	}

	tx, err := r.db.BeginTx(ctx, &sql.TxOptions{
		Isolation: sql.LevelReadCommitted,
	})
	if err != nil {
		return err
	}
	defer tx.Rollback()

	pending := *application
	pending.Status = "pending"
	pending.CreatedAt = time.Now().UTC()
	pending.UpdatedAt = pending.CreatedAt

	var clientID uint
	var jobStatus string
	var requiresRightToWork bool
	err = tx.QueryRowContext(ctx, `
        SELECT client_id, status, requires_right_to_work
FROM jobs
        WHERE id = $1
        FOR UPDATE
    `, pending.JobID).Scan(&clientID, &jobStatus, &requiresRightToWork)

	if errors.Is(err, sql.ErrNoRows) {
		return ErrInvalidInput
	}
	if err != nil {
		return err
	}

	if clientID == pending.CleanerID {
		return ErrCannotApplyToOwnJob
	}

	if strings.ToLower(strings.TrimSpace(jobStatus)) != "open" {
		return ErrJobNotOpen
	}

	if err := authorizeApplicationAccount(
		ctx, tx, pending.CleanerID,
	); err != nil {
		return err
	}
	if requiresRightToWork {
		var verificationID uint

		err := tx.QueryRowContext(ctx, `
        SELECT id
        FROM verification_requests
        WHERE user_id = $1
          AND company_id IS NULL
          AND verification_type = 'right_to_work'
          AND status = 'approved'
          AND (expires_at IS NULL OR expires_at > CURRENT_TIMESTAMP)
        ORDER BY id DESC
        LIMIT 1
        FOR SHARE
    `, pending.CleanerID).Scan(&verificationID)

		if errors.Is(err, sql.ErrNoRows) {
			return ErrRightToWorkRequired
		}

		if err != nil {
			return fmt.Errorf("%w: %w", ErrVerificationUnavailable, err)
		}
	}

	accessRepo := subscriptionaccess.NewTransactionalSQLRepository(tx)

	if err := accessRepo.EnsureUserUsage(ctx, pending.CleanerID); err != nil {
		return fmt.Errorf("initialize application usage: %w", err)
	}

	var lockedUserID uint

	err = tx.QueryRowContext(ctx, `
        SELECT user_id
        FROM user_usage
        WHERE user_id = $1
        FOR UPDATE
    `, pending.CleanerID).Scan(&lockedUserID)

	if err != nil {
		return fmt.Errorf("lock application usage: %w", err)
	}

	_, err = tx.ExecContext(ctx, `
        INSERT INTO user_daily_access (
            user_id,
            access_date,
            applications_today,
            jobs_posted_today,
            created_at,
            updated_at
        )
        VALUES ($1, CURRENT_DATE, 0, 0, $2, $2)
        ON CONFLICT (user_id, access_date)
        DO NOTHING
    `, pending.CleanerID, pending.CreatedAt)

	if err != nil {
		return err
	}

	err = tx.QueryRowContext(ctx, `
        SELECT user_id
        FROM user_daily_access
        WHERE user_id = $1
          AND access_date = CURRENT_DATE
        FOR UPDATE
    `, pending.CleanerID).Scan(&lockedUserID)

	if err != nil {
		return fmt.Errorf("lock daily application usage: %w", err)
	}

	if err := lockApplicationSubscription(ctx, tx, pending.CleanerID); err != nil {
		return err
	}

	if err := checkAccess(ctx, tx, pending.CleanerID); err != nil {
		return err
	}

	lifetimeRepo := subscriptionaccess.NewTransactionalSQLRepository(tx)

	lifetimeStatus, err := lifetimeRepo.GetCleanerAccessStatus(
		ctx,
		pending.CleanerID,
	)
	if err != nil {
		return err
	}

	if lifetimeStatus == nil {
		return subscriptionaccess.ErrAccessNotFound
	}

	consumeFreeApplication := 0

	if subscriptionaccess.ConsumesLifetimeAllowance(
		lifetimeStatus.Premium,
		lifetimeStatus.TrialActive,
		lifetimeStatus.LaunchGraceActive,
		false,
	) {
		if !subscriptionaccess.LifetimeAllowanceAvailable(
			lifetimeStatus.FreeApplicationsUsed,
			lifetimeStatus.FreeApplicationLimit,
		) {
			return subscriptionaccess.ErrApplicationLimitReached
		}

		consumeFreeApplication = 1
	}

	talentPoolEntryID, err := resolveTalentPoolApplicationProvenance(
		ctx, tx, pending.JobID, clientID, pending.CleanerID,
	)
	if err != nil {
		return err
	}

	err = tx.QueryRowContext(ctx, `
        INSERT INTO applications (
            job_id,
            cleaner_id,
            cover_message,
            proposed_rate,
            status,
            created_at,
            updated_at,
            talent_pool_entry_id
        )
        VALUES ($1, $2, $3, $4, $5, $6, $7, $8)
        RETURNING id
    `,
		pending.JobID,
		pending.CleanerID,
		pending.CoverMessage,
		pending.ProposedRate,
		pending.Status,
		pending.CreatedAt,
		pending.UpdatedAt,
		talentPoolEntryID,
	).Scan(&pending.ID)

	if err != nil {
		if strings.Contains(
			strings.ToLower(err.Error()),
			"duplicate key",
		) {
			return ErrAlreadyApplied
		}
		return err
	}

	result, err := tx.ExecContext(ctx, `
        UPDATE user_usage
        SET application_count = application_count + 1,
free_applications_used = free_applications_used + $3,
            updated_at = $2
        WHERE user_id = $1
    `, pending.CleanerID, pending.UpdatedAt, consumeFreeApplication)

	if err != nil {
		return err
	}

	if err := requireApplicationUsageRow(result); err != nil {
		return err
	}

	result, err = tx.ExecContext(ctx, `
        UPDATE user_daily_access
        SET applications_today = applications_today + 1,
            updated_at = $2
        WHERE user_id = $1
          AND access_date = CURRENT_DATE
    `, pending.CleanerID, pending.UpdatedAt)

	if err != nil {
		return err
	}

	if err := requireApplicationUsageRow(result); err != nil {
		return err
	}

	result, err = tx.ExecContext(ctx, `
        INSERT INTO application_timeline (
            application_id,
            status,
            actor_user_id,
            note,
            created_at
        )
        VALUES ($1, $2, $3, $4, $5)
    `,
		pending.ID,
		pending.Status,
		pending.CleanerID,
		"Application submitted",
		pending.CreatedAt,
	)

	if err != nil {
		return fmt.Errorf("record application timeline: %w", err)
	}

	if err := requireApplicationUsageRow(result); err != nil {
		return fmt.Errorf("application timeline integrity: %w", err)
	}

	if err := tx.Commit(); err != nil {
		return err
	}

	*application = pending

	return nil
}

func requireApplicationUsageRow(result sql.Result) error {
	if result == nil {
		return errors.New("missing application usage result")
	}

	affected, err := result.RowsAffected()
	if err != nil {
		return err
	}

	if affected != 1 {
		return fmt.Errorf(
			"expected one application usage row, got %d",
			affected,
		)
	}

	return nil
}

func lockApplicationSubscription(
	ctx context.Context,
	tx *sql.Tx,
	userID uint,
) error {
	var planID sql.NullInt64

	err := tx.QueryRowContext(ctx, `
        SELECT plan_id
        FROM user_subscriptions
        WHERE user_id = $1
        FOR SHARE
    `, userID).Scan(&planID)

	if errors.Is(err, sql.ErrNoRows) {
		return nil
	}

	if err != nil {
		return fmt.Errorf("lock application subscription: %w", err)
	}

	if !planID.Valid {
		return nil
	}

	var lockedPlanID int64

	err = tx.QueryRowContext(ctx, `
        SELECT id
        FROM subscription_plans
        WHERE id = $1
        FOR SHARE
    `, planID.Int64).Scan(&lockedPlanID)

	if errors.Is(err, sql.ErrNoRows) {
		return nil
	}

	if err != nil {
		return fmt.Errorf("lock application subscription plan: %w", err)
	}

	return nil
}
