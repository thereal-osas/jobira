package companyaccounts

import (
	"context"
	"database/sql"
	"errors"
	"strings"
	"time"
)

type SQLRepository struct {
	db *sql.DB
}

func NewSQLRepository(db *sql.DB) *SQLRepository {
	return &SQLRepository{db: db}
}

func (r *SQLRepository) CreateCompany(ctx context.Context, company *Company) error {
	return r.CreateCompanyWithOwner(ctx, company)
}

func (r *SQLRepository) CreateCompanyWithOwner(ctx context.Context, company *Company) error {
	tx, err := r.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()

	if company == nil || company.OwnerID == 0 {
		return ErrInvalidInput
	}

	var ownerRole, ownerFamily, ownerStatus string

	err = tx.QueryRowContext(ctx, `
        SELECT role,
               COALESCE(account_family, ''),
               account_status
        FROM users
        WHERE id = $1
        FOR UPDATE
    `, company.OwnerID).Scan(
		&ownerRole,
		&ownerFamily,
		&ownerStatus,
	)

	if errors.Is(err, sql.ErrNoRows) {
		return ErrForbidden
	}
	if err != nil {
		return err
	}

	if err := authorizeCompanyOwnerIdentity(
		ownerRole,
		ownerFamily,
		ownerStatus,
		company.AccountType,
	); err != nil {
		return err
	}

	now := time.Now()

	err = tx.QueryRowContext(
		ctx,
		`
		INSERT INTO companies (
			owner_id,
			account_type,
			name,
			description,
			created_at,
			updated_at
		)
			VALUES ($1, $2, $3, $4, $5, $5)
			RETURNING id, created_at, updated_at`,
		company.OwnerID,
		company.AccountType,
		company.Name,
		company.Description,
		now,
	).Scan(
		&company.ID,
		&company.CreatedAt,
		&company.UpdatedAt,
	)

	if err != nil {
		return err
	}

	_, err = tx.ExecContext(
		ctx,
		`
		INSERT INTO company_members (
			company_id,
			user_id,
			role,
			status,
			created_at
		)
		VALUES ($1, $2, 'owner', 'active', $3)`,
		company.ID,
		company.OwnerID,
		now,
	)

	if err != nil {
		return err
	}

	return tx.Commit()
}

func (r *SQLRepository) addDuoMemberTransaction(
	ctx context.Context,
	companyID uint,
	userID uint,
	role string,
) error {
	tx, err := r.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()

	// Find the company owner before acquiring locks.
	var ownerID uint

	err = tx.QueryRowContext(
		ctx,
		`SELECT owner_id FROM companies WHERE id = $1`,
		companyID,
	).Scan(&ownerID)

	if errors.Is(err, sql.ErrNoRows) {
		return ErrCompanyNotFound
	}
	if err != nil {
		return err
	}

	// Lock the owner first so membership and subscription
	// operations can eventually share the same lock.
	var lockedOwnerID uint

	err = tx.QueryRowContext(
		ctx,
		`SELECT id FROM users WHERE id = $1 FOR UPDATE`,
		ownerID,
	).Scan(&lockedOwnerID)

	if err != nil {
		return err
	}

	// Lock the company second and verify its owner has not changed.
	var lockedCompanyID uint
	var confirmedOwnerID uint

	err = tx.QueryRowContext(
		ctx,
		`SELECT id, owner_id FROM companies WHERE id = $1 FOR UPDATE`,
		companyID,
	).Scan(&lockedCompanyID, &confirmedOwnerID)

	if errors.Is(err, sql.ErrNoRows) {
		return ErrCompanyNotFound
	}
	if err != nil {
		return err
	}

	if confirmedOwnerID != ownerID {
		return ErrForbidden
	}

	if errors.Is(err, sql.ErrNoRows) {
		return ErrCompanyNotFound
	}
	if err != nil {
		return err
	}

	var planType string
	var seatLimit int

	err = tx.QueryRowContext(
		ctx,
		`SELECT sp.plan_type, (CASE
    WHEN sp.plan_type = 'company'
     AND sp.subscription_tier IN ('standard', 'premium')
    THEN sp.included_permanent_seats + COALESCE((
        SELECT pse.quantity
        FROM company_paid_seat_entitlements pse
        JOIN company_seat_prices csp
          ON csp.billing_interval = pse.billing_interval
         AND csp.stripe_price_id = pse.stripe_price_id
        WHERE us.promotional = FALSE
          AND pse.user_id = c.owner_id
          AND pse.plan_id = sp.id
          AND pse.stripe_subscription_id = us.stripe_subscription_id
          AND pse.billing_interval = sp.billing_interval
          AND pse.paid_period_end > NOW()
          AND pse.paid_period_end <= us.current_period_end
          AND pse.quantity > 0
          AND pse.quantity <= 2147483643
    ), 0)
    ELSE sp.cleaner_seat_limit
END)
		 FROM companies c
JOIN users workspace_owner
  ON workspace_owner.id = c.owner_id
JOIN LATERAL (
    SELECT
        paid.plan_id,
        paid.stripe_subscription_id,
        paid.current_period_end,
        paid.updated_at,
        FALSE AS promotional
    FROM user_subscriptions paid
    JOIN subscription_plans paid_plan
      ON paid_plan.id = paid.plan_id
    WHERE paid.user_id = c.owner_id
      AND paid_plan.plan_type = c.account_type
      AND paid.status = 'active'
      AND paid.current_period_end >
          (NOW() AT TIME ZONE 'UTC')
      AND (
          paid.cancel_at IS NULL
          OR paid.cancel_at >
              (NOW() AT TIME ZONE 'UTC')
      )

    UNION ALL

    SELECT
        standard.id AS plan_id,
        NULL AS stripe_subscription_id,
        (
            date_trunc(
                'month',
                pas.launch_grace_started_at
            )
            + INTERVAL '2 months'
            + (
                pas.launch_grace_started_at
                - date_trunc(
                    'month',
                    pas.launch_grace_started_at
                )
            )
        ) AS current_period_end,
        pas.updated_at,
        TRUE AS promotional
    FROM platform_access_settings pas
    JOIN subscription_plans standard
      ON standard.plan_type = c.account_type
     AND standard.role_type = workspace_owner.role
     AND standard.subscription_tier = 'standard'
     AND standard.billing_interval = 'monthly'
     AND standard.is_active = TRUE
    WHERE pas.id = (
        SELECT MAX(id)
        FROM platform_access_settings
    )
      AND pas.launch_grace_enabled = TRUE
      AND pas.launch_grace_started_at IS NOT NULL
      AND pas.launch_grace_started_at <=
          (NOW() AT TIME ZONE 'UTC')
      AND (NOW() AT TIME ZONE 'UTC') < (
          date_trunc(
              'month',
              pas.launch_grace_started_at
          )
          + INTERVAL '2 months'
          + (
              pas.launch_grace_started_at
              - date_trunc(
                  'month',
                  pas.launch_grace_started_at
              )
          )
      )
      AND workspace_owner.account_status = 'active'
      AND workspace_owner.account_family = c.account_type
      AND (
          (
              c.account_type IN ('duo', 'small_team')
              AND workspace_owner.role = 'cleaner'
          )
          OR (
              c.account_type = 'company'
              AND workspace_owner.role = 'company'
          )
      )
      AND NOT EXISTS (
          SELECT 1
          FROM user_subscriptions existing
          JOIN subscription_plans existing_plan
            ON existing_plan.id = existing.plan_id
          WHERE existing.user_id = c.owner_id
            AND existing_plan.plan_type = c.account_type
            AND existing.status = 'active'
            AND existing.current_period_end >
                (NOW() AT TIME ZONE 'UTC')
            AND (
                existing.cancel_at IS NULL
                OR existing.cancel_at >
                    (NOW() AT TIME ZONE 'UTC')
            )
      )
) us ON TRUE
JOIN subscription_plans sp
  ON sp.id = us.plan_id
WHERE c.id = $1
		   AND c.account_type = sp.plan_type
		   AND sp.plan_type IN ('duo', 'small_team', 'company')
		 ORDER BY us.updated_at DESC
		 LIMIT 1`,
		companyID,
	).Scan(&planType, &seatLimit)

	if errors.Is(err, sql.ErrNoRows) {
		return ErrSeatPlanNotFound
	}
	if err != nil {
		return err
	}

	if planType != "duo" || role != "cleaner" {
		return ErrForbidden
	}

	var usedSeats int

	err = tx.QueryRowContext(
		ctx,
		`SELECT COUNT(*)
		 FROM company_members
		 WHERE company_id = $1
		   AND role IN ('owner', 'cleaner')
		   AND status = 'active'`,
		companyID,
	).Scan(&usedSeats)
	if err != nil {
		return err
	}

	if seatLimit <= 0 || usedSeats >= seatLimit {
		return ErrSeatLimitReached
	}

	_, err = tx.ExecContext(
		ctx,
		`INSERT INTO company_members (
			company_id, user_id, role, status, created_at
		) VALUES ($1, $2, $3, 'active', $4)`,
		companyID,
		userID,
		role,
		time.Now(),
	)
	if err != nil {
		if strings.Contains(strings.ToLower(err.Error()), "duplicate key") {
			return ErrMemberExists
		}
		return err
	}

	return tx.Commit()
}

func (r *SQLRepository) addNonDuoMemberTransaction(
	ctx context.Context,
	companyID uint,
	userID uint,
	role string,
) error {
	tx, err := r.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()

	var ownerID uint
	err = tx.QueryRowContext(ctx,
		`SELECT owner_id FROM companies WHERE id = $1`,
		companyID,
	).Scan(&ownerID)
	if errors.Is(err, sql.ErrNoRows) {
		return ErrCompanyNotFound
	}
	if err != nil {
		return err
	}

	var lockedOwnerID uint
	err = tx.QueryRowContext(ctx,
		`SELECT id FROM users WHERE id = $1 FOR UPDATE`,
		ownerID,
	).Scan(&lockedOwnerID)
	if err != nil {
		return err
	}

	var lockedCompanyID, confirmedOwnerID uint
	err = tx.QueryRowContext(ctx,
		`SELECT id, owner_id FROM companies WHERE id = $1 FOR UPDATE`,
		companyID,
	).Scan(&lockedCompanyID, &confirmedOwnerID)
	if errors.Is(err, sql.ErrNoRows) {
		return ErrCompanyNotFound
	}
	if err != nil {
		return err
	}
	if confirmedOwnerID != ownerID {
		return ErrForbidden
	}

	var planType string
	var seatLimit int
	err = tx.QueryRowContext(ctx, `
        SELECT sp.plan_type, (CASE
    WHEN sp.plan_type = 'company'
     AND sp.subscription_tier IN ('standard', 'premium')
    THEN sp.included_permanent_seats + COALESCE((
        SELECT pse.quantity
        FROM company_paid_seat_entitlements pse
        JOIN company_seat_prices csp
          ON csp.billing_interval = pse.billing_interval
         AND csp.stripe_price_id = pse.stripe_price_id
        WHERE us.promotional = FALSE
          AND pse.user_id = c.owner_id
          AND pse.plan_id = sp.id
          AND pse.stripe_subscription_id = us.stripe_subscription_id
          AND pse.billing_interval = sp.billing_interval
          AND pse.paid_period_end > NOW()
          AND pse.paid_period_end <= us.current_period_end
          AND pse.quantity > 0
          AND pse.quantity <= 2147483643
    ), 0)
    ELSE sp.cleaner_seat_limit
END)
        FROM companies c
JOIN users workspace_owner
  ON workspace_owner.id = c.owner_id
JOIN LATERAL (
    SELECT
        paid.plan_id,
        paid.stripe_subscription_id,
        paid.current_period_end,
        paid.updated_at,
        FALSE AS promotional
    FROM user_subscriptions paid
    JOIN subscription_plans paid_plan
      ON paid_plan.id = paid.plan_id
    WHERE paid.user_id = c.owner_id
      AND paid_plan.plan_type = c.account_type
      AND paid.status = 'active'
      AND paid.current_period_end >
          (NOW() AT TIME ZONE 'UTC')
      AND (
          paid.cancel_at IS NULL
          OR paid.cancel_at >
              (NOW() AT TIME ZONE 'UTC')
      )

    UNION ALL

    SELECT
        standard.id AS plan_id,
        NULL AS stripe_subscription_id,
        (
            date_trunc(
                'month',
                pas.launch_grace_started_at
            )
            + INTERVAL '2 months'
            + (
                pas.launch_grace_started_at
                - date_trunc(
                    'month',
                    pas.launch_grace_started_at
                )
            )
        ) AS current_period_end,
        pas.updated_at,
        TRUE AS promotional
    FROM platform_access_settings pas
    JOIN subscription_plans standard
      ON standard.plan_type = c.account_type
     AND standard.role_type = workspace_owner.role
     AND standard.subscription_tier = 'standard'
     AND standard.billing_interval = 'monthly'
     AND standard.is_active = TRUE
    WHERE pas.id = (
        SELECT MAX(id)
        FROM platform_access_settings
    )
      AND pas.launch_grace_enabled = TRUE
      AND pas.launch_grace_started_at IS NOT NULL
      AND pas.launch_grace_started_at <=
          (NOW() AT TIME ZONE 'UTC')
      AND (NOW() AT TIME ZONE 'UTC') < (
          date_trunc(
              'month',
              pas.launch_grace_started_at
          )
          + INTERVAL '2 months'
          + (
              pas.launch_grace_started_at
              - date_trunc(
                  'month',
                  pas.launch_grace_started_at
              )
          )
      )
      AND workspace_owner.account_status = 'active'
      AND workspace_owner.account_family = c.account_type
      AND (
          (
              c.account_type IN ('duo', 'small_team')
              AND workspace_owner.role = 'cleaner'
          )
          OR (
              c.account_type = 'company'
              AND workspace_owner.role = 'company'
          )
      )
      AND NOT EXISTS (
          SELECT 1
          FROM user_subscriptions existing
          JOIN subscription_plans existing_plan
            ON existing_plan.id = existing.plan_id
          WHERE existing.user_id = c.owner_id
            AND existing_plan.plan_type = c.account_type
            AND existing.status = 'active'
            AND existing.current_period_end >
                (NOW() AT TIME ZONE 'UTC')
            AND (
                existing.cancel_at IS NULL
                OR existing.cancel_at >
                    (NOW() AT TIME ZONE 'UTC')
            )
      )
) us ON TRUE
JOIN subscription_plans sp
  ON sp.id = us.plan_id
WHERE c.id = $1
          AND c.account_type = sp.plan_type
          AND sp.plan_type IN ('small_team', 'company')
        ORDER BY us.updated_at DESC
        LIMIT 1`,
		companyID,
	).Scan(&planType, &seatLimit)
	if errors.Is(err, sql.ErrNoRows) {
		return ErrSeatPlanNotFound
	}
	if err != nil {
		return err
	}
	if planType != "small_team" && planType != "company" {
		return ErrForbidden
	}

	if commercialMemberConsumesSeat(planType, role, "active") {
		var usedSeats int
		err = tx.QueryRowContext(ctx, `
            SELECT COUNT(*)
            FROM company_members
            WHERE company_id = $1
              AND (role = 'cleaner' OR ($2 = 'company' AND role = 'admin'))
              AND status = 'active'`,
			companyID, planType,
		).Scan(&usedSeats)
		if err != nil {
			return err
		}
		if seatLimit <= 0 || usedSeats >= seatLimit {
			return ErrSeatLimitReached
		}
	}

	_, err = tx.ExecContext(ctx, `
        INSERT INTO company_members (
            company_id, user_id, role, status, created_at
        ) VALUES ($1, $2, $3, 'active', $4)`,
		companyID, userID, role, time.Now(),
	)
	if err != nil {
		if strings.Contains(strings.ToLower(err.Error()), "duplicate key") {
			return ErrMemberExists
		}
		return err
	}

	return tx.Commit()
}
func (r *SQLRepository) AddMember(
	ctx context.Context,
	companyID uint,
	userID uint,
	role string,
) error {
	access, err := r.GetCompanySubscriptionAccess(ctx, companyID)
	if err != nil {
		return err
	}

	if access == nil {
		return ErrSeatPlanNotFound
	}

	if access.PlanType == "duo" {
		return r.addDuoMemberTransaction(ctx, companyID, userID, role)
	}

	if access.PlanType == "small_team" || access.PlanType == "company" {
		return r.addNonDuoMemberTransaction(ctx, companyID, userID, role)
	}

	return ErrSeatPlanNotFound
}
func (r *SQLRepository) RemoveMember(
	ctx context.Context,
	companyID uint,
	userID uint,
) error {
	query := `
		DELETE FROM company_members
		WHERE company_id = $1
		AND user_id = $2
	`

	result, err := r.db.ExecContext(
		ctx,
		query,
		companyID,
		userID,
	)
	if err != nil {
		return err
	}

	rowsAffected, err :=
		result.RowsAffected()
	if err != nil {
		return err
	}

	if rowsAffected == 0 {
		return ErrMemberNotFound
	}

	return nil
}

func (r *SQLRepository) ListMembers(
	ctx context.Context,
	companyID uint,
) ([]CompanyMember, error) {
	query := `
		SELECT
			cm.id,
			cm.company_id,
			cm.user_id,
			u.full_name,
			cm.role,
			cm.status,

			COALESCE(
				cp.is_verified,
				FALSE
			),

			COALESCE(
				cp.reliability_score,
				0
			),

			COALESCE(
				cp.badge,
				cr.badge,
				'New Cleaner'
			),

			cm.created_at

		FROM company_members cm

		JOIN users u
			ON u.id = cm.user_id

		LEFT JOIN cleaner_profiles cp
			ON cp.user_id = cm.user_id

		LEFT JOIN cleaner_reputation cr
			ON cr.cleaner_id = cm.user_id

		WHERE cm.company_id = $1

		ORDER BY
			CASE cm.role
				WHEN 'owner' THEN 1
				WHEN 'admin' THEN 2
				ELSE 3
			END,
			cm.status DESC,
			u.full_name ASC
	`

	rows, err := r.db.QueryContext(
		ctx,
		query,
		companyID,
	)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	members := make(
		[]CompanyMember,
		0,
	)

	for rows.Next() {
		var member CompanyMember

		if err := rows.Scan(
			&member.ID,
			&member.CompanyID,
			&member.UserID,
			&member.FullName,
			&member.Role,
			&member.Status,
			&member.IsVerified,
			&member.ReliabilityScore,
			&member.Badge,
			&member.CreatedAt,
		); err != nil {
			return nil, err
		}

		members = append(
			members,
			member,
		)
	}

	if err := rows.Err(); err != nil {
		return nil, err
	}

	return members, nil
}

func (r *SQLRepository) GetCleanerSeatLimit(ctx context.Context, companyID uint) (int, error) {
	query := `
		SELECT
			(CASE
    WHEN sp.plan_type = 'company'
     AND sp.subscription_tier IN ('standard', 'premium')
    THEN sp.included_permanent_seats + COALESCE((
        SELECT pse.quantity
        FROM company_paid_seat_entitlements pse
        JOIN company_seat_prices csp
          ON csp.billing_interval = pse.billing_interval
         AND csp.stripe_price_id = pse.stripe_price_id
        WHERE us.promotional = FALSE
          AND pse.user_id = c.owner_id
          AND pse.plan_id = sp.id
          AND pse.stripe_subscription_id = us.stripe_subscription_id
          AND pse.billing_interval = sp.billing_interval
          AND pse.paid_period_end > NOW()
          AND pse.paid_period_end <= us.current_period_end
          AND pse.quantity > 0
          AND pse.quantity <= 2147483643
    ), 0)
    ELSE sp.cleaner_seat_limit
END)
		FROM companies c
JOIN users workspace_owner
  ON workspace_owner.id = c.owner_id
JOIN LATERAL (
    SELECT
        paid.plan_id,
        paid.stripe_subscription_id,
        paid.current_period_end,
        paid.updated_at,
        FALSE AS promotional
    FROM user_subscriptions paid
    JOIN subscription_plans paid_plan
      ON paid_plan.id = paid.plan_id
    WHERE paid.user_id = c.owner_id
      AND paid_plan.plan_type = c.account_type
      AND paid.status = 'active'
      AND paid.current_period_end >
          (NOW() AT TIME ZONE 'UTC')
      AND (
          paid.cancel_at IS NULL
          OR paid.cancel_at >
              (NOW() AT TIME ZONE 'UTC')
      )

    UNION ALL

    SELECT
        standard.id AS plan_id,
        NULL AS stripe_subscription_id,
        (
            date_trunc(
                'month',
                pas.launch_grace_started_at
            )
            + INTERVAL '2 months'
            + (
                pas.launch_grace_started_at
                - date_trunc(
                    'month',
                    pas.launch_grace_started_at
                )
            )
        ) AS current_period_end,
        pas.updated_at,
        TRUE AS promotional
    FROM platform_access_settings pas
    JOIN subscription_plans standard
      ON standard.plan_type = c.account_type
     AND standard.role_type = workspace_owner.role
     AND standard.subscription_tier = 'standard'
     AND standard.billing_interval = 'monthly'
     AND standard.is_active = TRUE
    WHERE pas.id = (
        SELECT MAX(id)
        FROM platform_access_settings
    )
      AND pas.launch_grace_enabled = TRUE
      AND pas.launch_grace_started_at IS NOT NULL
      AND pas.launch_grace_started_at <=
          (NOW() AT TIME ZONE 'UTC')
      AND (NOW() AT TIME ZONE 'UTC') < (
          date_trunc(
              'month',
              pas.launch_grace_started_at
          )
          + INTERVAL '2 months'
          + (
              pas.launch_grace_started_at
              - date_trunc(
                  'month',
                  pas.launch_grace_started_at
              )
          )
      )
      AND workspace_owner.account_status = 'active'
      AND workspace_owner.account_family = c.account_type
      AND (
          (
              c.account_type IN ('duo', 'small_team')
              AND workspace_owner.role = 'cleaner'
          )
          OR (
              c.account_type = 'company'
              AND workspace_owner.role = 'company'
          )
      )
      AND NOT EXISTS (
          SELECT 1
          FROM user_subscriptions existing
          JOIN subscription_plans existing_plan
            ON existing_plan.id = existing.plan_id
          WHERE existing.user_id = c.owner_id
            AND existing_plan.plan_type = c.account_type
            AND existing.status = 'active'
            AND existing.current_period_end >
                (NOW() AT TIME ZONE 'UTC')
            AND (
                existing.cancel_at IS NULL
                OR existing.cancel_at >
                    (NOW() AT TIME ZONE 'UTC')
            )
      )
) us ON TRUE
JOIN subscription_plans sp
  ON sp.id = us.plan_id
WHERE c.id = $1
		AND c.account_type = sp.plan_type
		AND sp.plan_type IN ('duo', 'small_team', 'company')

		ORDER BY us.updated_at DESC
		LIMIT 1
	`

	var seatLimit int

	err := r.db.QueryRowContext(
		ctx,
		query,
		companyID,
	).Scan(
		&seatLimit,
	)

	if errors.Is(
		err,
		sql.ErrNoRows,
	) {
		return 0,
			ErrSeatPlanNotFound
	}

	if err != nil {
		return 0, err
	}

	return seatLimit, nil
}

func (r *SQLRepository) GetCompanySubscriptionAccess(
	ctx context.Context,
	companyID uint,
) (*CompanySubscriptionAccess, error) {
	query := `
		SELECT
			sp.plan_type,
			(CASE
    WHEN sp.plan_type = 'company'
     AND sp.subscription_tier IN ('standard', 'premium')
    THEN sp.included_permanent_seats + COALESCE((
        SELECT pse.quantity
        FROM company_paid_seat_entitlements pse
        JOIN company_seat_prices csp
          ON csp.billing_interval = pse.billing_interval
         AND csp.stripe_price_id = pse.stripe_price_id
        WHERE us.promotional = FALSE
          AND pse.user_id = c.owner_id
          AND pse.plan_id = sp.id
          AND pse.stripe_subscription_id = us.stripe_subscription_id
          AND pse.billing_interval = sp.billing_interval
          AND pse.paid_period_end > NOW()
          AND pse.paid_period_end <= us.current_period_end
          AND pse.quantity > 0
          AND pse.quantity <= 2147483643
    ), 0)
    ELSE sp.cleaner_seat_limit
END)
		FROM companies c
JOIN users workspace_owner
  ON workspace_owner.id = c.owner_id
JOIN LATERAL (
    SELECT
        paid.plan_id,
        paid.stripe_subscription_id,
        paid.current_period_end,
        paid.updated_at,
        FALSE AS promotional
    FROM user_subscriptions paid
    JOIN subscription_plans paid_plan
      ON paid_plan.id = paid.plan_id
    WHERE paid.user_id = c.owner_id
      AND paid_plan.plan_type = c.account_type
      AND paid.status = 'active'
      AND paid.current_period_end >
          (NOW() AT TIME ZONE 'UTC')
      AND (
          paid.cancel_at IS NULL
          OR paid.cancel_at >
              (NOW() AT TIME ZONE 'UTC')
      )

    UNION ALL

    SELECT
        standard.id AS plan_id,
        NULL AS stripe_subscription_id,
        (
            date_trunc(
                'month',
                pas.launch_grace_started_at
            )
            + INTERVAL '2 months'
            + (
                pas.launch_grace_started_at
                - date_trunc(
                    'month',
                    pas.launch_grace_started_at
                )
            )
        ) AS current_period_end,
        pas.updated_at,
        TRUE AS promotional
    FROM platform_access_settings pas
    JOIN subscription_plans standard
      ON standard.plan_type = c.account_type
     AND standard.role_type = workspace_owner.role
     AND standard.subscription_tier = 'standard'
     AND standard.billing_interval = 'monthly'
     AND standard.is_active = TRUE
    WHERE pas.id = (
        SELECT MAX(id)
        FROM platform_access_settings
    )
      AND pas.launch_grace_enabled = TRUE
      AND pas.launch_grace_started_at IS NOT NULL
      AND pas.launch_grace_started_at <=
          (NOW() AT TIME ZONE 'UTC')
      AND (NOW() AT TIME ZONE 'UTC') < (
          date_trunc(
              'month',
              pas.launch_grace_started_at
          )
          + INTERVAL '2 months'
          + (
              pas.launch_grace_started_at
              - date_trunc(
                  'month',
                  pas.launch_grace_started_at
              )
          )
      )
      AND workspace_owner.account_status = 'active'
      AND workspace_owner.account_family = c.account_type
      AND (
          (
              c.account_type IN ('duo', 'small_team')
              AND workspace_owner.role = 'cleaner'
          )
          OR (
              c.account_type = 'company'
              AND workspace_owner.role = 'company'
          )
      )
      AND NOT EXISTS (
          SELECT 1
          FROM user_subscriptions existing
          JOIN subscription_plans existing_plan
            ON existing_plan.id = existing.plan_id
          WHERE existing.user_id = c.owner_id
            AND existing_plan.plan_type = c.account_type
            AND existing.status = 'active'
            AND existing.current_period_end >
                (NOW() AT TIME ZONE 'UTC')
            AND (
                existing.cancel_at IS NULL
                OR existing.cancel_at >
                    (NOW() AT TIME ZONE 'UTC')
            )
      )
) us ON TRUE
JOIN subscription_plans sp
  ON sp.id = us.plan_id
WHERE c.id = $1
			AND c.account_type = sp.plan_type
			AND sp.plan_type IN ('duo', 'small_team', 'company')
		ORDER BY us.updated_at DESC
		LIMIT 1
	`

	var access CompanySubscriptionAccess

	err := r.db.QueryRowContext(
		ctx,
		query,
		companyID,
	).Scan(
		&access.PlanType,
		&access.CleanerSeatLimit,
	)

	if errors.Is(err, sql.ErrNoRows) {
		return nil, ErrSeatPlanNotFound
	}

	if err != nil {
		return nil, err
	}

	return &access, nil
}

func (r *SQLRepository) GetByID(ctx context.Context, companyID uint) (*Company, error) {
	query := `
		SELECT
			id,
			owner_id,
			COALESCE(account_type, '') AS account_type,
			name,
			description,
			created_at,
			updated_at
		FROM companies
		WHERE id = $1
		LIMIT 1
	`

	var company Company

	err := r.db.QueryRowContext(ctx, query, companyID).Scan(
		&company.ID,
		&company.OwnerID,
		&company.AccountType,
		&company.Name,
		&company.Description,
		&company.CreatedAt,
		&company.UpdatedAt,
	)

	if errors.Is(err, sql.ErrNoRows) {
		return nil, ErrCompanyNotFound
	}

	if err != nil {
		return nil, err
	}

	return &company, nil
}

func (r *SQLRepository) GetMember(ctx context.Context, companyID uint, userID uint) (*CompanyMember, error) {
	query := `
		SELECT
			cm.id,
			cm.company_id,
			cm.user_id,
			u.full_name,
			cm.role,
			cm.status,

			COALESCE(
			cp.is_verified,
			FALSE
			),

			COALESCE(
				cp.reliability_score,
				0
			),

			COALESCE(
			cp.badge,
			cr.badge,
			'New Cleaner'
			),

			cm.created_at

		FROM company_members cm

		JOIN users u
			ON u.id = cm.user_id

		LEFT JOIN cleaner_profiles cp
			ON cp.user_id = cm.user_id

		LEFT JOIN cleaner_reputation cr
			ON cr.cleaner_id = cm.user_id

		WHERE cm.company_id = $1
		AND cm.user_id = $2
		LIMIT 1
	`

	var member CompanyMember

	err := r.db.QueryRowContext(
		ctx,
		query,
		companyID,
		userID,
	).Scan(
		&member.ID,
		&member.CompanyID,
		&member.UserID,
		&member.FullName,
		&member.Role,
		&member.Status,
		&member.IsVerified,
		&member.ReliabilityScore,
		&member.Badge,
		&member.CreatedAt,
	)

	if errors.Is(
		err,
		sql.ErrNoRows,
	) {
		return nil,
			ErrMemberNotFound
	}

	if err != nil {
		return nil, err
	}

	return &member, nil
}

func (r *SQLRepository) CountActiveCleanerSeats(ctx context.Context, companyID uint) (int, error) {
	query := `
		SELECT COUNT(*)
		FROM company_members
		WHERE company_id = $1
		AND (
    role = 'cleaner'
    OR (
        role = 'admin'
        AND EXISTS (
            SELECT 1 FROM companies c
            WHERE c.id = company_members.company_id
              AND c.account_type = 'company'
        )
    )
)
		AND status = 'active'
	`

	var count int

	err := r.db.QueryRowContext(
		ctx,
		query,
		companyID,
	).Scan(
		&count,
	)
	if err != nil {
		return 0, err
	}

	return count, nil
}

func (r *SQLRepository) CountActiveDuoSeats(ctx context.Context, companyID uint) (int, error) {
	query := `
		SELECT COUNT(*)
		FROM company_members
		WHERE company_id = $1
		AND role IN ('owner', 'cleaner')
		AND status = 'active'
	`

	var count int

	err := r.db.QueryRowContext(
		ctx,
		query,
		companyID,
	).Scan(&count)

	if err != nil {
		return 0, err
	}

	return count, nil
}

func (r *SQLRepository) updateDuoMemberRoleTransaction(
	ctx context.Context,
	companyID uint,
	userID uint,
	newRole string,
) error {
	tx, err := r.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()

	// Retrieve the company owner before acquiring locks.
	var ownerID uint

	err = tx.QueryRowContext(
		ctx,
		`SELECT owner_id FROM companies WHERE id = $1`,
		companyID,
	).Scan(&ownerID)

	if errors.Is(err, sql.ErrNoRows) {
		return ErrCompanyNotFound
	}
	if err != nil {
		return err
	}

	// Lock the owner first.
	var lockedOwnerID uint

	err = tx.QueryRowContext(
		ctx,
		`SELECT id FROM users WHERE id = $1 FOR UPDATE`,
		ownerID,
	).Scan(&lockedOwnerID)

	if errors.Is(err, sql.ErrNoRows) {
		return ErrCompanyNotFound
	}
	if err != nil {
		return err
	}

	// Lock the company second and verify ownership.
	var lockedCompanyID uint
	var confirmedOwnerID uint

	err = tx.QueryRowContext(
		ctx,
		`SELECT id, owner_id FROM companies WHERE id = $1 FOR UPDATE`,
		companyID,
	).Scan(&lockedCompanyID, &confirmedOwnerID)

	if errors.Is(err, sql.ErrNoRows) {
		return ErrCompanyNotFound
	}
	if err != nil {
		return err
	}

	if confirmedOwnerID != ownerID {
		return ErrForbidden
	}

	var planType string
	var seatLimit int

	err = tx.QueryRowContext(
		ctx,
		`SELECT sp.plan_type, (CASE
    WHEN sp.plan_type = 'company'
     AND sp.subscription_tier IN ('standard', 'premium')
    THEN sp.included_permanent_seats + COALESCE((
        SELECT pse.quantity
        FROM company_paid_seat_entitlements pse
        JOIN company_seat_prices csp
          ON csp.billing_interval = pse.billing_interval
         AND csp.stripe_price_id = pse.stripe_price_id
        WHERE us.promotional = FALSE
          AND pse.user_id = c.owner_id
          AND pse.plan_id = sp.id
          AND pse.stripe_subscription_id = us.stripe_subscription_id
          AND pse.billing_interval = sp.billing_interval
          AND pse.paid_period_end > NOW()
          AND pse.paid_period_end <= us.current_period_end
          AND pse.quantity > 0
          AND pse.quantity <= 2147483643
    ), 0)
    ELSE sp.cleaner_seat_limit
END)
		 FROM companies c
JOIN users workspace_owner
  ON workspace_owner.id = c.owner_id
JOIN LATERAL (
    SELECT
        paid.plan_id,
        paid.stripe_subscription_id,
        paid.current_period_end,
        paid.updated_at,
        FALSE AS promotional
    FROM user_subscriptions paid
    JOIN subscription_plans paid_plan
      ON paid_plan.id = paid.plan_id
    WHERE paid.user_id = c.owner_id
      AND paid_plan.plan_type = c.account_type
      AND paid.status = 'active'
      AND paid.current_period_end >
          (NOW() AT TIME ZONE 'UTC')
      AND (
          paid.cancel_at IS NULL
          OR paid.cancel_at >
              (NOW() AT TIME ZONE 'UTC')
      )

    UNION ALL

    SELECT
        standard.id AS plan_id,
        NULL AS stripe_subscription_id,
        (
            date_trunc(
                'month',
                pas.launch_grace_started_at
            )
            + INTERVAL '2 months'
            + (
                pas.launch_grace_started_at
                - date_trunc(
                    'month',
                    pas.launch_grace_started_at
                )
            )
        ) AS current_period_end,
        pas.updated_at,
        TRUE AS promotional
    FROM platform_access_settings pas
    JOIN subscription_plans standard
      ON standard.plan_type = c.account_type
     AND standard.role_type = workspace_owner.role
     AND standard.subscription_tier = 'standard'
     AND standard.billing_interval = 'monthly'
     AND standard.is_active = TRUE
    WHERE pas.id = (
        SELECT MAX(id)
        FROM platform_access_settings
    )
      AND pas.launch_grace_enabled = TRUE
      AND pas.launch_grace_started_at IS NOT NULL
      AND pas.launch_grace_started_at <=
          (NOW() AT TIME ZONE 'UTC')
      AND (NOW() AT TIME ZONE 'UTC') < (
          date_trunc(
              'month',
              pas.launch_grace_started_at
          )
          + INTERVAL '2 months'
          + (
              pas.launch_grace_started_at
              - date_trunc(
                  'month',
                  pas.launch_grace_started_at
              )
          )
      )
      AND workspace_owner.account_status = 'active'
      AND workspace_owner.account_family = c.account_type
      AND (
          (
              c.account_type IN ('duo', 'small_team')
              AND workspace_owner.role = 'cleaner'
          )
          OR (
              c.account_type = 'company'
              AND workspace_owner.role = 'company'
          )
      )
      AND NOT EXISTS (
          SELECT 1
          FROM user_subscriptions existing
          JOIN subscription_plans existing_plan
            ON existing_plan.id = existing.plan_id
          WHERE existing.user_id = c.owner_id
            AND existing_plan.plan_type = c.account_type
            AND existing.status = 'active'
            AND existing.current_period_end >
                (NOW() AT TIME ZONE 'UTC')
            AND (
                existing.cancel_at IS NULL
                OR existing.cancel_at >
                    (NOW() AT TIME ZONE 'UTC')
            )
      )
) us ON TRUE
JOIN subscription_plans sp
  ON sp.id = us.plan_id
WHERE c.id = $1
		   AND c.account_type = sp.plan_type
		   AND sp.plan_type IN ('duo', 'small_team', 'company')
		 ORDER BY us.updated_at DESC
		 LIMIT 1`,
		companyID,
	).Scan(&planType, &seatLimit)

	if errors.Is(err, sql.ErrNoRows) {
		return ErrSeatPlanNotFound
	}
	if err != nil {
		return err
	}

	if planType != "duo" {
		return ErrForbidden
	}

	if newRole != "cleaner" {
		return ErrForbidden
	}

	var currentRole, status string

	err = tx.QueryRowContext(
		ctx,
		`SELECT role, status
		 FROM company_members
		 WHERE company_id = $1
		   AND user_id = $2`,
		companyID,
		userID,
	).Scan(&currentRole, &status)

	if errors.Is(err, sql.ErrNoRows) {
		return ErrMemberNotFound
	}
	if err != nil {
		return err
	}

	if currentRole == "owner" {
		return ErrForbidden
	}

	if currentRole == newRole {
		return tx.Commit()
	}

	if status == "active" {
		var usedSeats int

		err = tx.QueryRowContext(
			ctx,
			`SELECT COUNT(*)
			 FROM company_members
			 WHERE company_id = $1
			   AND role IN ('owner', 'cleaner')
			   AND status = 'active'`,
			companyID,
		).Scan(&usedSeats)
		if err != nil {
			return err
		}

		if seatLimit <= 0 || usedSeats >= seatLimit {
			return ErrSeatLimitReached
		}
	}

	result, err := tx.ExecContext(
		ctx,
		`UPDATE company_members
		 SET role = $1
		 WHERE company_id = $2
		   AND user_id = $3`,
		newRole,
		companyID,
		userID,
	)
	if err != nil {
		return err
	}

	rowsAffected, err := result.RowsAffected()
	if err != nil {
		return err
	}

	if rowsAffected == 0 {
		return ErrMemberNotFound
	}

	return tx.Commit()
}

func (r *SQLRepository) updateNonDuoMemberTransaction(
	ctx context.Context,
	companyID uint,
	userID uint,
	newValue string,
	changeRole bool,
) error {
	tx, err := r.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()

	var ownerID uint
	err = tx.QueryRowContext(ctx,
		`SELECT owner_id FROM companies WHERE id = $1`,
		companyID,
	).Scan(&ownerID)
	if errors.Is(err, sql.ErrNoRows) {
		return ErrCompanyNotFound
	}
	if err != nil {
		return err
	}

	var lockedOwnerID uint
	err = tx.QueryRowContext(ctx,
		`SELECT id FROM users WHERE id = $1 FOR UPDATE`,
		ownerID,
	).Scan(&lockedOwnerID)
	if err != nil {
		return err
	}

	var lockedCompanyID, confirmedOwnerID uint
	err = tx.QueryRowContext(ctx,
		`SELECT id, owner_id FROM companies WHERE id = $1 FOR UPDATE`,
		companyID,
	).Scan(&lockedCompanyID, &confirmedOwnerID)
	if errors.Is(err, sql.ErrNoRows) {
		return ErrCompanyNotFound
	}
	if err != nil {
		return err
	}
	if confirmedOwnerID != ownerID {
		return ErrForbidden
	}

	var planType string
	var seatLimit int
	err = tx.QueryRowContext(ctx, `
        SELECT sp.plan_type, (CASE
    WHEN sp.plan_type = 'company'
     AND sp.subscription_tier IN ('standard', 'premium')
    THEN sp.included_permanent_seats + COALESCE((
        SELECT pse.quantity
        FROM company_paid_seat_entitlements pse
        JOIN company_seat_prices csp
          ON csp.billing_interval = pse.billing_interval
         AND csp.stripe_price_id = pse.stripe_price_id
        WHERE us.promotional = FALSE
          AND pse.user_id = c.owner_id
          AND pse.plan_id = sp.id
          AND pse.stripe_subscription_id = us.stripe_subscription_id
          AND pse.billing_interval = sp.billing_interval
          AND pse.paid_period_end > NOW()
          AND pse.paid_period_end <= us.current_period_end
          AND pse.quantity > 0
          AND pse.quantity <= 2147483643
    ), 0)
    ELSE sp.cleaner_seat_limit
END)
        FROM companies c
JOIN users workspace_owner
  ON workspace_owner.id = c.owner_id
JOIN LATERAL (
    SELECT
        paid.plan_id,
        paid.stripe_subscription_id,
        paid.current_period_end,
        paid.updated_at,
        FALSE AS promotional
    FROM user_subscriptions paid
    JOIN subscription_plans paid_plan
      ON paid_plan.id = paid.plan_id
    WHERE paid.user_id = c.owner_id
      AND paid_plan.plan_type = c.account_type
      AND paid.status = 'active'
      AND paid.current_period_end >
          (NOW() AT TIME ZONE 'UTC')
      AND (
          paid.cancel_at IS NULL
          OR paid.cancel_at >
              (NOW() AT TIME ZONE 'UTC')
      )

    UNION ALL

    SELECT
        standard.id AS plan_id,
        NULL AS stripe_subscription_id,
        (
            date_trunc(
                'month',
                pas.launch_grace_started_at
            )
            + INTERVAL '2 months'
            + (
                pas.launch_grace_started_at
                - date_trunc(
                    'month',
                    pas.launch_grace_started_at
                )
            )
        ) AS current_period_end,
        pas.updated_at,
        TRUE AS promotional
    FROM platform_access_settings pas
    JOIN subscription_plans standard
      ON standard.plan_type = c.account_type
     AND standard.role_type = workspace_owner.role
     AND standard.subscription_tier = 'standard'
     AND standard.billing_interval = 'monthly'
     AND standard.is_active = TRUE
    WHERE pas.id = (
        SELECT MAX(id)
        FROM platform_access_settings
    )
      AND pas.launch_grace_enabled = TRUE
      AND pas.launch_grace_started_at IS NOT NULL
      AND pas.launch_grace_started_at <=
          (NOW() AT TIME ZONE 'UTC')
      AND (NOW() AT TIME ZONE 'UTC') < (
          date_trunc(
              'month',
              pas.launch_grace_started_at
          )
          + INTERVAL '2 months'
          + (
              pas.launch_grace_started_at
              - date_trunc(
                  'month',
                  pas.launch_grace_started_at
              )
          )
      )
      AND workspace_owner.account_status = 'active'
      AND workspace_owner.account_family = c.account_type
      AND (
          (
              c.account_type IN ('duo', 'small_team')
              AND workspace_owner.role = 'cleaner'
          )
          OR (
              c.account_type = 'company'
              AND workspace_owner.role = 'company'
          )
      )
      AND NOT EXISTS (
          SELECT 1
          FROM user_subscriptions existing
          JOIN subscription_plans existing_plan
            ON existing_plan.id = existing.plan_id
          WHERE existing.user_id = c.owner_id
            AND existing_plan.plan_type = c.account_type
            AND existing.status = 'active'
            AND existing.current_period_end >
                (NOW() AT TIME ZONE 'UTC')
            AND (
                existing.cancel_at IS NULL
                OR existing.cancel_at >
                    (NOW() AT TIME ZONE 'UTC')
            )
      )
) us ON TRUE
JOIN subscription_plans sp
  ON sp.id = us.plan_id
WHERE c.id = $1
          AND c.account_type = sp.plan_type
          AND sp.plan_type IN ('small_team', 'company')
        ORDER BY us.updated_at DESC
        LIMIT 1`,
		companyID,
	).Scan(&planType, &seatLimit)
	if errors.Is(err, sql.ErrNoRows) {
		return ErrSeatPlanNotFound
	}
	if err != nil {
		return err
	}

	if planType != "small_team" && planType != "company" {
		return ErrForbidden
	}

	var currentRole, currentStatus string
	err = tx.QueryRowContext(ctx, `
        SELECT role, status
        FROM company_members
        WHERE company_id = $1 AND user_id = $2`,
		companyID, userID,
	).Scan(&currentRole, &currentStatus)
	if errors.Is(err, sql.ErrNoRows) {
		return ErrMemberNotFound
	}
	if err != nil {
		return err
	}

	if userID == ownerID || currentRole == "owner" {
		return ErrForbidden
	}

	if changeRole {
		if newValue != "admin" && newValue != "cleaner" {
			return ErrInvalidInput
		}
	} else if newValue != "active" && newValue != "inactive" {
		return ErrInvalidInput
	}

	nextRole, nextStatus := currentRole, currentStatus

	if changeRole {
		nextRole = newValue
	} else {
		nextStatus = newValue
	}

	needsSeat := commercialMemberNeedsSeat(
		planType,
		currentRole,
		currentStatus,
		nextRole,
		nextStatus,
	)
	if needsSeat {
		var usedSeats int
		err = tx.QueryRowContext(ctx, `
            SELECT COUNT(*)
            FROM company_members
            WHERE company_id = $1
              AND (role = 'cleaner' OR ($2 = 'company' AND role = 'admin'))
              AND status = 'active'`,
			companyID, planType).Scan(&usedSeats)
		if err != nil {
			return err
		}
		if seatLimit <= 0 || usedSeats >= seatLimit {
			return ErrSeatLimitReached
		}
	}

	query := `UPDATE company_members SET status = $1
              WHERE company_id = $2 AND user_id = $3`
	if changeRole {
		query = `UPDATE company_members SET role = $1
                 WHERE company_id = $2 AND user_id = $3`
	}

	result, err := tx.ExecContext(
		ctx, query, newValue, companyID, userID,
	)
	if err != nil {
		return err
	}

	affected, err := result.RowsAffected()
	if err != nil {
		return err
	}
	if affected == 0 {
		return ErrMemberNotFound
	}

	return tx.Commit()
}
func (r *SQLRepository) UpdateMemberRole(
	ctx context.Context,
	companyID uint,
	userID uint,
	role string,
) error {
	access, err := r.GetCompanySubscriptionAccess(ctx, companyID)
	if err != nil {
		return err
	}
	if access == nil {
		return ErrSeatPlanNotFound
	}

	if access.PlanType == "duo" {
		return r.updateDuoMemberRoleTransaction(
			ctx, companyID, userID, role,
		)
	}

	if access.PlanType == "small_team" ||
		access.PlanType == "company" {
		return r.updateNonDuoMemberTransaction(
			ctx, companyID, userID, role, true,
		)
	}

	return ErrSeatPlanNotFound
}
func (r *SQLRepository) CountMembersByRolesAndStatus(ctx context.Context, companyID uint, role string, status string) (int, error) {
	query := `
		SELECT COUNT(*)
		FROM company_members
		WHERE company_id = $1
		AND ($2 = '' OR role = $2)
		AND ($3 = '' OR status = $3)
	`

	var count int

	err := r.db.QueryRowContext(
		ctx,
		query,
		companyID,
		role,
		status,
	).Scan(
		&count,
	)
	if err != nil {
		return 0, err
	}

	return count, nil
}

func (r *SQLRepository) reactivateDuoMemberTransaction(
	ctx context.Context,
	companyID uint,
	userID uint,
) error {
	tx, err := r.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()

	// Retrieve the company owner before acquiring locks.
	var ownerID uint

	err = tx.QueryRowContext(
		ctx,
		`SELECT owner_id FROM companies WHERE id = $1`,
		companyID,
	).Scan(&ownerID)

	if errors.Is(err, sql.ErrNoRows) {
		return ErrCompanyNotFound
	}
	if err != nil {
		return err
	}

	// Lock the owner first.
	var lockedOwnerID uint

	err = tx.QueryRowContext(
		ctx,
		`SELECT id FROM users WHERE id = $1 FOR UPDATE`,
		ownerID,
	).Scan(&lockedOwnerID)

	if errors.Is(err, sql.ErrNoRows) {
		return ErrCompanyNotFound
	}
	if err != nil {
		return err
	}

	// Lock the company second and revalidate ownership.
	var lockedCompanyID uint
	var confirmedOwnerID uint

	err = tx.QueryRowContext(
		ctx,
		`SELECT id, owner_id FROM companies WHERE id = $1 FOR UPDATE`,
		companyID,
	).Scan(&lockedCompanyID, &confirmedOwnerID)

	if errors.Is(err, sql.ErrNoRows) {
		return ErrCompanyNotFound
	}
	if err != nil {
		return err
	}

	if confirmedOwnerID != ownerID {
		return ErrForbidden
	}
	if errors.Is(err, sql.ErrNoRows) {
		return ErrCompanyNotFound
	}
	if err != nil {
		return err
	}

	var planType string
	var seatLimit int

	err = tx.QueryRowContext(
		ctx,
		`SELECT sp.plan_type, (CASE
    WHEN sp.plan_type = 'company'
     AND sp.subscription_tier IN ('standard', 'premium')
    THEN sp.included_permanent_seats + COALESCE((
        SELECT pse.quantity
        FROM company_paid_seat_entitlements pse
        JOIN company_seat_prices csp
          ON csp.billing_interval = pse.billing_interval
         AND csp.stripe_price_id = pse.stripe_price_id
        WHERE us.promotional = FALSE
          AND pse.user_id = c.owner_id
          AND pse.plan_id = sp.id
          AND pse.stripe_subscription_id = us.stripe_subscription_id
          AND pse.billing_interval = sp.billing_interval
          AND pse.paid_period_end > NOW()
          AND pse.paid_period_end <= us.current_period_end
          AND pse.quantity > 0
          AND pse.quantity <= 2147483643
    ), 0)
    ELSE sp.cleaner_seat_limit
END)
		 FROM companies c
JOIN users workspace_owner
  ON workspace_owner.id = c.owner_id
JOIN LATERAL (
    SELECT
        paid.plan_id,
        paid.stripe_subscription_id,
        paid.current_period_end,
        paid.updated_at,
        FALSE AS promotional
    FROM user_subscriptions paid
    JOIN subscription_plans paid_plan
      ON paid_plan.id = paid.plan_id
    WHERE paid.user_id = c.owner_id
      AND paid_plan.plan_type = c.account_type
      AND paid.status = 'active'
      AND paid.current_period_end >
          (NOW() AT TIME ZONE 'UTC')
      AND (
          paid.cancel_at IS NULL
          OR paid.cancel_at >
              (NOW() AT TIME ZONE 'UTC')
      )

    UNION ALL

    SELECT
        standard.id AS plan_id,
        NULL AS stripe_subscription_id,
        (
            date_trunc(
                'month',
                pas.launch_grace_started_at
            )
            + INTERVAL '2 months'
            + (
                pas.launch_grace_started_at
                - date_trunc(
                    'month',
                    pas.launch_grace_started_at
                )
            )
        ) AS current_period_end,
        pas.updated_at,
        TRUE AS promotional
    FROM platform_access_settings pas
    JOIN subscription_plans standard
      ON standard.plan_type = c.account_type
     AND standard.role_type = workspace_owner.role
     AND standard.subscription_tier = 'standard'
     AND standard.billing_interval = 'monthly'
     AND standard.is_active = TRUE
    WHERE pas.id = (
        SELECT MAX(id)
        FROM platform_access_settings
    )
      AND pas.launch_grace_enabled = TRUE
      AND pas.launch_grace_started_at IS NOT NULL
      AND pas.launch_grace_started_at <=
          (NOW() AT TIME ZONE 'UTC')
      AND (NOW() AT TIME ZONE 'UTC') < (
          date_trunc(
              'month',
              pas.launch_grace_started_at
          )
          + INTERVAL '2 months'
          + (
              pas.launch_grace_started_at
              - date_trunc(
                  'month',
                  pas.launch_grace_started_at
              )
          )
      )
      AND workspace_owner.account_status = 'active'
      AND workspace_owner.account_family = c.account_type
      AND (
          (
              c.account_type IN ('duo', 'small_team')
              AND workspace_owner.role = 'cleaner'
          )
          OR (
              c.account_type = 'company'
              AND workspace_owner.role = 'company'
          )
      )
      AND NOT EXISTS (
          SELECT 1
          FROM user_subscriptions existing
          JOIN subscription_plans existing_plan
            ON existing_plan.id = existing.plan_id
          WHERE existing.user_id = c.owner_id
            AND existing_plan.plan_type = c.account_type
            AND existing.status = 'active'
            AND existing.current_period_end >
                (NOW() AT TIME ZONE 'UTC')
            AND (
                existing.cancel_at IS NULL
                OR existing.cancel_at >
                    (NOW() AT TIME ZONE 'UTC')
            )
      )
) us ON TRUE
JOIN subscription_plans sp
  ON sp.id = us.plan_id
WHERE c.id = $1
		   AND c.account_type = sp.plan_type
		   AND sp.plan_type IN ('duo', 'small_team', 'company')
		 ORDER BY us.updated_at DESC
		 LIMIT 1`,
		companyID,
	).Scan(&planType, &seatLimit)

	if errors.Is(err, sql.ErrNoRows) {
		return ErrSeatPlanNotFound
	}
	if err != nil {
		return err
	}

	if planType != "duo" {
		return ErrForbidden
	}

	var role, status string

	err = tx.QueryRowContext(
		ctx,
		`SELECT role, status
		 FROM company_members
		 WHERE company_id = $1
		   AND user_id = $2`,
		companyID,
		userID,
	).Scan(&role, &status)

	if errors.Is(err, sql.ErrNoRows) {
		return ErrMemberNotFound
	}
	if err != nil {
		return err
	}

	if role != "cleaner" {
		return ErrForbidden
	}

	if status == "active" {
		return tx.Commit()
	}

	var usedSeats int

	err = tx.QueryRowContext(
		ctx,
		`SELECT COUNT(*)
		 FROM company_members
		 WHERE company_id = $1
		   AND role IN ('owner', 'cleaner')
		   AND status = 'active'`,
		companyID,
	).Scan(&usedSeats)
	if err != nil {
		return err
	}

	if seatLimit <= 0 || usedSeats >= seatLimit {
		return ErrSeatLimitReached
	}

	result, err := tx.ExecContext(
		ctx,
		`UPDATE company_members
		 SET status = 'active'
		 WHERE company_id = $1
		   AND user_id = $2
		   AND role = 'cleaner'
		   AND status = 'inactive'`,
		companyID,
		userID,
	)
	if err != nil {
		return err
	}

	rowsAffected, err := result.RowsAffected()
	if err != nil {
		return err
	}
	if rowsAffected == 0 {
		return ErrMemberNotFound
	}

	return tx.Commit()
}

func (r *SQLRepository) UpdateMemberStatus(
	ctx context.Context,
	companyID uint,
	userID uint,
	status string,
) error {
	if status == "active" {
		access, err := r.GetCompanySubscriptionAccess(ctx, companyID)
		if err != nil {
			return err
		}
		if access == nil {
			return ErrSeatPlanNotFound
		}

		if access.PlanType == "duo" {
			return r.reactivateDuoMemberTransaction(
				ctx, companyID, userID,
			)
		}

		if access.PlanType == "small_team" ||
			access.PlanType == "company" {
			return r.updateNonDuoMemberTransaction(
				ctx, companyID, userID, status, false,
			)
		}

		return ErrSeatPlanNotFound
	}

	query := `
        UPDATE company_members
        SET status = $1
        WHERE company_id = $2
          AND user_id = $3
    `

	result, err := r.db.ExecContext(
		ctx, query, status, companyID, userID,
	)
	if err != nil {
		return err
	}

	affected, err := result.RowsAffected()
	if err != nil {
		return err
	}
	if affected == 0 {
		return ErrMemberNotFound
	}

	return nil
}

func (r *SQLRepository) ListCompaniesForUser(ctx context.Context, userID uint) ([]CompanyMembership, error) {
	query := `
		SELECT
			c.id,
			c.owner_id,
			c.name,
			COALESCE(c.description, ''),
			c.created_at,
			c.updated_at,
			cm.role,
			cm.status
		FROM company_members cm
		JOIN companies c
			ON c.id = cm.company_id
		WHERE cm.user_id = $1
		ORDER BY c.created_at ASC, c.id ASC
	`

	rows, err := r.db.QueryContext(ctx, query, userID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	memberships := []CompanyMembership{}

	for rows.Next() {
		var membership CompanyMembership

		if err := rows.Scan(
			&membership.Company.ID,
			&membership.Company.OwnerID,
			&membership.Company.Name,
			&membership.Company.Description,
			&membership.Company.CreatedAt,
			&membership.Company.UpdatedAt,
			&membership.Role,
			&membership.Status,
		); err != nil {
			return nil, err
		}

		memberships = append(memberships, membership)
	}

	if err := rows.Err(); err != nil {
		return nil, err
	}

	return memberships, nil
}

func authorizeCompanyOwnerIdentity(
	role string,
	family string,
	status string,
	accountType string,
) error {
	if status != "active" {
		return ErrForbidden
	}

	switch accountType {
	case "duo", "small_team":
		if role == "cleaner" && family == accountType {
			return nil
		}
	case "company", "recruiter":
		if role == accountType && family == accountType {
			return nil
		}
	}

	return ErrForbidden
}
