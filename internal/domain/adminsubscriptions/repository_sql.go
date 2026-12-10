package adminsubscriptions

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"time"
)

type SQLRepository struct {
	db *sql.DB
}

func NewSQLRepository(db *sql.DB) *SQLRepository {
	return &SQLRepository{db: db}
}

func (r *SQLRepository) ListPlans(ctx context.Context) ([]AdminSubscriptionPlan, error) {
	query := `
	SELECT
		id,
		name,
		role_type,
		price_pence,
		billing_interval,
		application_limit,
		job_post_limit,
		cleaner_seat_limit,
		is_active,
		created_at,
		updated_at
	FROM subscription_plans
	ORDER BY id ASC
	`

	rows, err := r.db.QueryContext(ctx, query)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var plans []AdminSubscriptionPlan

	for rows.Next() {
		var plan AdminSubscriptionPlan

		err := rows.Scan(
			&plan.ID,
			&plan.Name,
			&plan.RoleType,
			&plan.PricePence,
			&plan.BillingInterval,
			&plan.ApplicationLimit,
			&plan.JobPostLimit,
			&plan.CleanerSeatLimit,
			&plan.IsActive,
			&plan.CreatedAt,
			&plan.UpdatedAt,
		)
		if err != nil {
			return nil, err
		}

		plans = append(plans, plan)
	}

	if err := rows.Err(); err != nil {
		return nil, err
	}

	return plans, nil
}

func (r *SQLRepository) CreatePlan(ctx context.Context, plan *AdminSubscriptionPlan) error {
	adminID, err := requireAuditAdmin(ctx)
	if err != nil {
		return err
	}

	tx, err := r.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()

	query := `
		INSERT INTO subscription_plans (
			name,
			role_type,
			price_pence,
			billing_interval,
			application_limit,
			job_post_limit,
			cleaner_seat_limit,
			is_active,
			created_at,
			updated_at
		)
	VALUES ($1, $2, $3, $4, $5, $6, $7, true, $8, $8)
	RETURNING id, is_active, created_at, updated_at
	`
	now := time.Now()

	err = tx.QueryRowContext(
		ctx,
		query,
		plan.Name,
		plan.RoleType,
		plan.PricePence,
		plan.BillingInterval,
		plan.ApplicationLimit,
		plan.JobPostLimit,
		plan.CleanerSeatLimit,
		now,
	).Scan(
		&plan.ID,
		&plan.IsActive,
		&plan.CreatedAt,
		&plan.UpdatedAt,
	)

	if err != nil {
		return err
	}

	if err := recordSubscriptionAudit(
		ctx, tx, adminID,
		"subscription.plan.create",
		"subscription_plan",
		plan.ID,
		nil,
		subscriptionPlanAuditState(plan),
	); err != nil {
		return err
	}

	return tx.Commit()
}

func (r *SQLRepository) UpdatePlan(ctx context.Context, plan *AdminSubscriptionPlan) error {
	adminID, err := requireAuditAdmin(ctx)
	if err != nil {
		return err
	}

	tx, err := r.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()

	previousPlan, err := lockSubscriptionPlan(ctx, tx, plan.ID)
	if err != nil {
		return err
	}

	query := `
		UPDATE subscription_plans
		SET
			name = $1,
			role_type = $2,
			price_pence = $3,
			billing_interval = $4,
			application_limit = $5,
			job_post_limit = $6,
			cleaner_seat_limit = $7,
			is_active = $8,
			updated_at = $9
		WHERE id = $10
	`

	result, err := tx.ExecContext(
		ctx,
		query,
		plan.Name,
		plan.RoleType,
		plan.PricePence,
		plan.BillingInterval,
		plan.ApplicationLimit,
		plan.JobPostLimit,
		plan.CleanerSeatLimit,
		plan.IsActive,
		time.Now(),
		plan.ID,
	)
	if err != nil {
		return err
	}

	rowsAffected, err := result.RowsAffected()
	if err != nil {
		return err
	}

	if rowsAffected == 0 {
		return ErrPlanNotFound
	}

	if err := recordSubscriptionAudit(
		ctx, tx, adminID,
		"subscription.plan.update",
		"subscription_plan",
		plan.ID,
		subscriptionPlanAuditState(previousPlan),
		subscriptionPlanAuditState(plan),
	); err != nil {
		return err
	}

	return tx.Commit()
}

func (r *SQLRepository) DisablePlan(ctx context.Context, planID uint) error {
	adminID, err := requireAuditAdmin(ctx)
	if err != nil {
		return err
	}

	tx, err := r.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()

	previousPlan, err := lockSubscriptionPlan(ctx, tx, planID)
	if err != nil {
		return err
	}

	query := `
		UPDATE subscription_plans
		SET is_active = false,
			updated_at = $1
		WHERE id = $2
	`

	result, err := tx.ExecContext(ctx, query, time.Now(), planID)
	if err != nil {
		return err
	}

	rowsAffected, err := result.RowsAffected()
	if err != nil {
		return err
	}

	if rowsAffected == 0 {
		return ErrPlanNotFound
	}

	previousState := subscriptionPlanAuditState(previousPlan)
	previousPlan.IsActive = false

	if err := recordSubscriptionAudit(
		ctx, tx, adminID,
		"subscription.plan.disable",
		"subscription_plan",
		planID,
		previousState,
		subscriptionPlanAuditState(previousPlan),
	); err != nil {
		return err
	}

	return tx.Commit()
}

func (r *SQLRepository) ListUserSubscriptions(ctx context.Context) ([]AdminUserSubscription, error) {
	query := `
	SELECT
		us.id,
		us.user_id,
		u.email,
		u.full_name,
		us.plan_id,
		sp.name,
		us.status,
		us.trial_started_at,
		us.trial_ends_at,
		us.current_period_start,
		us.current_period_end,
		us.created_at,
		us.updated_at
	FROM user_subscriptions us
	INNER JOIN users u ON u.id = us.user_id
	LEFT JOIN subscription_plans sp ON sp.id = us.plan_id
	ORDER BY us.created_at DESC
	`

	rows, err := r.db.QueryContext(ctx, query)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var subscriptions []AdminUserSubscription

	for rows.Next() {
		var sub AdminUserSubscription
		var planID sql.NullInt64
		var PlanName sql.NullString
		var trialEndsAt sql.NullTime
		var CurrentPeriodStart sql.NullTime
		var CurrentPeriodEnd sql.NullTime

		err := rows.Scan(
			&sub.ID,
			&sub.UserID,
			&sub.UserEmail,
			&sub.UserFullName,
			&planID,
			&PlanName,
			&sub.Status,
			&sub.TrialStartedAt,
			&trialEndsAt,
			&CurrentPeriodStart,
			&CurrentPeriodEnd,
			&sub.CreatedAt,
			&sub.UpdatedAt,
		)
		if err != nil {
			return nil, err
		}

		if planID.Valid {
			value := uint(planID.Int64)
			sub.PlanID = &value
		}

		if PlanName.Valid {
			value := PlanName.String
			sub.PlanName = &value
		}

		if trialEndsAt.Valid {
			sub.TrialEndsAt = &trialEndsAt.Time
		}

		if CurrentPeriodStart.Valid {
			sub.CurrentPeriodStart = &CurrentPeriodStart.Time
		}

		if CurrentPeriodEnd.Valid {
			sub.CurrentPeriodEnd = &CurrentPeriodEnd.Time
		}

		subscriptions = append(subscriptions, sub)
	}

	if err := rows.Err(); err != nil {
		return nil, err
	}

	return subscriptions, nil
}

func (r *SQLRepository) GetUserSubscriptions(ctx context.Context, userID uint) (*AdminUserSubscription, error) {
	query := `
		SELECT
			us.id,
			us.user_id,
			u.email,
			u.full_name,
			us.plan_id,
			sp.name,
			us.status,
			us.trial_started_at,
			us.trial_ends_at,
			us.current_period_start,
			us.current_period_end,
			us.created_at,
			us.updated_at
		FROM user_subscriptions us
		INNER JOIN users u ON u.id = us.user_id
		LEFT JOIN subscription_plans sp ON sp.id = us.plan_id
		WHERE us.user_id = $1
		LIMIT 1
	`

	var sub AdminUserSubscription
	var planID sql.NullInt64
	var planName sql.NullString
	var trialEndsAt sql.NullTime
	var currentPeriodStart sql.NullTime
	var currentPeriodEnd sql.NullTime

	err := r.db.QueryRowContext(ctx, query, userID).Scan(
		&sub.ID,
		&sub.UserID,
		&sub.UserEmail,
		&sub.UserFullName,
		&planID,
		&planName,
		&sub.Status,
		&sub.TrialStartedAt,
		&trialEndsAt,
		&currentPeriodStart,
		&currentPeriodEnd,
		&sub.CreatedAt,
		&sub.UpdatedAt,
	)

	if errors.Is(err, sql.ErrNoRows) {
		return nil, ErrSubscriptionNotFound
	}

	if err != nil {
		return nil, err
	}

	if planID.Valid {
		value := uint(planID.Int64)
		sub.PlanID = &value
	}

	if planName.Valid {
		value := planName.String
		sub.PlanName = &value
	}

	if trialEndsAt.Valid {
		sub.TrialEndsAt = &trialEndsAt.Time
	}

	if currentPeriodStart.Valid {
		sub.CurrentPeriodStart = &currentPeriodStart.Time
	}

	if currentPeriodEnd.Valid {
		sub.CurrentPeriodEnd = &currentPeriodEnd.Time
	}

	return &sub, nil
}

func (r *SQLRepository) CreateOrUpdateUserSubscription(
	ctx context.Context,
	userID uint,
	planID uint,
	status string,
) error {
	adminID, err := requireAuditAdmin(ctx)
	if err != nil {
		return err
	}

	tx, err := r.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()

	// Coordinate with billing and company membership transactions.
	var lockedUserID uint

	err = tx.QueryRowContext(
		ctx,
		`SELECT id FROM users WHERE id = $1 FOR UPDATE`,
		userID,
	).Scan(&lockedUserID)
	if err != nil {
		return err
	}

	// The generic admin endpoint must not overwrite Stripe-managed billing.
	var stripeSubscriptionID sql.NullString
	var existingPlanID sql.NullInt64
	var existingStatus sql.NullString
	var existingStart sql.NullTime
	var existingEnd sql.NullTime

	err = tx.QueryRowContext(
		ctx,
		`SELECT stripe_subscription_id,
                plan_id,
                status,
                current_period_start,
                current_period_end
         FROM user_subscriptions
         WHERE user_id = $1
         FOR UPDATE`,
		userID,
	).Scan(
		&stripeSubscriptionID,
		&existingPlanID,
		&existingStatus,
		&existingStart,
		&existingEnd,
	)

	if err != nil && !errors.Is(err, sql.ErrNoRows) {
		return err
	}

	if stripeSubscriptionID.Valid &&
		stripeSubscriptionID.String != "" {
		return ErrStripeManagedSubscription
	}

	now := time.Now()

	var periodStart interface{}
	var periodEnd interface{}

	if status == "active" {
		var interval string

		err = tx.QueryRowContext(
			ctx,
			`SELECT billing_interval FROM subscription_plans WHERE id = $1 AND is_active = true FOR SHARE`,
			planID,
		).Scan(&interval)
		if err != nil {
			return err
		}

		var oldPlanID uint
		if existingPlanID.Valid && existingPlanID.Int64 > 0 {
			oldPlanID = uint(existingPlanID.Int64)
		}

		start, end, periodErr := selectSubscriptionPeriod(
			now,
			interval,
			oldPlanID,
			planID,
			existingStatus.String,
			existingStart.Time,
			existingEnd.Time,
		)
		if periodErr != nil {
			return periodErr
		}

		periodStart = start
		periodEnd = end
	}

	query := `
        INSERT INTO user_subscriptions (
            user_id,
            plan_id,
            status,
            trial_started_at,
            current_period_start,
            current_period_end,
            created_at,
            updated_at
        )
        VALUES ($1, $2, $3, $4, $5, $6, $4, $4)
        ON CONFLICT (user_id)
        DO UPDATE SET
            plan_id = EXCLUDED.plan_id,
            status = EXCLUDED.status,
            current_period_start = EXCLUDED.current_period_start,
            current_period_end = EXCLUDED.current_period_end,
            updated_at = EXCLUDED.updated_at
        WHERE NULLIF(user_subscriptions.stripe_subscription_id, '') IS NULL
    `

	result, err := tx.ExecContext(
		ctx,
		query,
		userID,
		planID,
		status,
		now,
		periodStart,
		periodEnd,
	)
	if err != nil {
		return err
	}

	affected, err := result.RowsAffected()
	if err != nil {
		return err
	}
	if affected == 0 {
		return ErrStripeManagedSubscription
	}

	previousState := map[string]string{}

	if existingPlanID.Valid {
		previousState["plan_id"] = fmt.Sprint(existingPlanID.Int64)
	}
	if existingStatus.Valid {
		previousState["status"] = existingStatus.String
	}
	if existingStart.Valid {
		previousState["current_period_start"] = existingStart.Time.UTC().Format(time.RFC3339Nano)
	}
	if existingEnd.Valid {
		previousState["current_period_end"] = existingEnd.Time.UTC().Format(time.RFC3339Nano)
	}

	newState := map[string]string{
		"plan_id": fmt.Sprint(planID),
		"status":  status,
	}

	if start, ok := periodStart.(time.Time); ok {
		newState["current_period_start"] = start.UTC().Format(time.RFC3339Nano)
	}
	if end, ok := periodEnd.(time.Time); ok {
		newState["current_period_end"] = end.UTC().Format(time.RFC3339Nano)
	}

	if err := recordSubscriptionAudit(
		ctx, tx, adminID,
		"subscription.user.update",
		"user",
		userID,
		previousState,
		newState,
	); err != nil {
		return err
	}

	return tx.Commit()
}
