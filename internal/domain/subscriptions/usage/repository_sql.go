package usage

import (
	"context"
	"database/sql"
	"errors"
	"time"
)

type SQLRepository struct {
	db transactionExecutor
}

func NewSQLRepository(db *sql.DB) *SQLRepository {
	return &SQLRepository{db: db}
}

func (r *SQLRepository) CreateIfNotExists(ctx context.Context, userID uint) error {
	if userID == 0 {
		return ErrInvalidInput
	}

	query := `
	 	INSERT INTO user_usage (
	 		user_id,
			application_count,
			job_post_count,
			free_application_limit,
			free_job_post_limit,
			monetisation_enabled,
			trial_started_at,
			created_at,
			updated_at 	
		)
			VALUES ($1, 0, 0, 5, 2, false, $2, $2, $2)
			ON CONFLICT (user_id) DO NOTHING 
	 `

	now := time.Now().UTC()

	_, err := r.db.ExecContext(ctx, query, userID, now)
	return err
}

func (r *SQLRepository) GetByUserID(ctx context.Context, userID uint) (*UserUsage, error) {
	if userID == 0 {
		return nil, ErrInvalidInput
	}

	query := `
		SELECT
			id, 
			user_id,
			application_count, 
			job_post_count,
			free_application_limit,
			free_job_post_limit,
free_applications_used,
free_job_posts_used,
			monetisation_enabled, 
			trial_started_at, 
			trial_ends_at, 
			created_at, 
			updated_at 
		FROM user_usage 
		WHERE user_id = $1 
		LIMIT 1 	
	`

	var usage UserUsage
	var trialEndsAt sql.NullTime

	err := r.db.QueryRowContext(ctx, query, userID).Scan(
		&usage.ID,
		&usage.UserID,
		&usage.ApplicationCount,
		&usage.JobPostCount,
		&usage.FreeApplicationLimit,
		&usage.FreeJobPostLimit,
		&usage.FreeApplicationsUsed,
		&usage.FreeJobPostsUsed,
		&usage.MonetisationEnabled,
		&usage.TrialStartedAt,
		&trialEndsAt,
		&usage.CreatedAt,
		&usage.UpdatedAt,
	)

	if errors.Is(err, sql.ErrNoRows) {
		return nil, ErrUsageNotFound
	}

	if err != nil {
		return nil, err
	}

	if trialEndsAt.Valid {
		usage.TrialEndsAt = &trialEndsAt.Time
	}

	return &usage, nil
}

func (r *SQLRepository) IncrementApplicationCount(ctx context.Context, userID uint) error {
	if userID == 0 {
		return ErrInvalidInput
	}

	if err := r.CreateIfNotExists(ctx, userID); err != nil {
		return err
	}

	query := `
		UPDATE user_usage
		SET application_count = application_count + 1, 
			updated_at = $1 
		WHERE user_id = $2 	
	`

	_, err := r.db.ExecContext(ctx, query, time.Now().UTC(), userID)
	return err
}

func (r *SQLRepository) IncrementJobPostCount(ctx context.Context, userID uint) error {
	if userID == 0 {
		return ErrInvalidInput
	}

	if err := r.CreateIfNotExists(ctx, userID); err != nil {
		return err
	}

	query := `
		UPDATE user_usage
		SET job_post_count = job_post_count + 1, 
			updated_at = $1 
		WHERE user_id = $2 	
	`

	_, err := r.db.ExecContext(ctx, query, time.Now().UTC(), userID)
	return err
}
func (r *SQLRepository) SetMonetisationEnabled(ctx context.Context, userID uint, enabled bool) error {
	if userID == 0 {
		return ErrInvalidInput
	}

	if err := r.CreateIfNotExists(ctx, userID); err != nil {
		return err
	}

	query := `
		UPDATE user_usage
		SET monetisation_enabled = $1, 
			updated_at = $2 
		WHERE user_id = $3  	
	`

	_, err := r.db.ExecContext(ctx, query, enabled, time.Now().UTC(), userID)
	return err
}

func (r *SQLRepository) GetUserSubscriptionAccess(ctx context.Context, userID uint) (*SubscriptionAccess, error) {

	if userID == 0 {
		return nil, ErrInvalidInput
	}
	query := `
		SELECT
			CASE
    WHEN NOT COALESCE(
        (sp.is_active = true OR us.status = 'active')
        AND (
            (sp.role_type = 'cleaner'
                AND sp.plan_type IN ('solo', 'duo', 'small_team'))
            OR (sp.role_type = 'company'
                AND sp.plan_type = 'company')
            OR (sp.role_type = 'recruiter'
                AND sp.plan_type = 'recruiter')
            OR (sp.role_type = 'client'
                AND sp.plan_type IN ('household', 'business_client'))
        ), false
    ) THEN 'ineligible'
    WHEN us.cancel_at IS NOT NULL
        AND us.cancel_at <= (NOW() AT TIME ZONE 'UTC')
        THEN 'expired'
    WHEN us.status = 'active'
        AND (
            us.current_period_end IS NULL
            OR us.current_period_end <= (NOW() AT TIME ZONE 'UTC')
        ) THEN 'expired'
    WHEN us.status = 'trial'
        AND (
            us.trial_started_at IS NULL
    OR us.trial_started_at > (NOW() AT TIME ZONE 'UTC')
    OR us.trial_ends_at IS NULL
    OR us.trial_ends_at <= us.trial_started_at
    OR us.trial_ends_at <= (NOW() AT TIME ZONE 'UTC')
    OR us.trial_started_at + INTERVAL '10 days'
        <= (NOW() AT TIME ZONE 'UTC')
        ) THEN 'expired'
    ELSE us.status
END,
CASE
    WHEN sp.role_type IN ('cleaner', 'company')
        THEN COALESCE(sp.application_limit, 0)
    ELSE 0
END,
COALESCE(sp.job_post_limit, 0)
		FROM user_subscriptions us
		LEFT JOIN subscription_plans sp
			ON sp.id = us.plan_id 
		WHERE us.user_id = $1 
		LIMIT 1		
	`

	var access SubscriptionAccess

	err := r.db.QueryRowContext(ctx, query, userID).Scan(
		&access.Status,
		&access.ApplicationLimit,
		&access.JobPostLimit,
	)

	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil
	}

	if err != nil {
		return nil, err
	}

	return &access, nil
}
