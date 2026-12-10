package subscriptionaccess

import (
	"context"
	"database/sql"
	"errors"
)

type PassportMediaAccessResolver struct{}

func (PassportMediaAccessResolver) ResolvePassportMediaTier(
	ctx context.Context,
	tx *sql.Tx,
	ownerID uint,
) (string, error) {
	return resolveAccountSubscriptionTier(
		ctx, tx, ownerID, passportMediaEligibleFamily,
	)
}

func ResolveAccountSubscriptionTier(
	ctx context.Context,
	tx *sql.Tx,
	ownerID uint,
) (string, error) {
	return resolveAccountSubscriptionTier(
		ctx, tx, ownerID, accountSubscriptionEligibleFamily,
	)
}

func accountSubscriptionEligibleFamily(role, family string) bool {
	return passportMediaEligibleFamily(role, family) ||
		(role == "recruiter" && family == "recruiter") ||
		(role == "client" &&
			(family == "household" || family == "business_client"))
}

func resolveAccountSubscriptionTier(
	ctx context.Context,
	tx *sql.Tx,
	ownerID uint,
	eligible func(string, string) bool,
) (string, error) {
	if tx == nil || ownerID == 0 {
		return "", ErrInvalidInput
	}

	var role, family, status string

	err := tx.QueryRowContext(ctx, `
        SELECT role, COALESCE(account_family, ''), account_status
        FROM users
        WHERE id = $1
        FOR SHARE
    `, ownerID).Scan(&role, &family, &status)

	if errors.Is(err, sql.ErrNoRows) {
		return "", ErrInvalidInput
	}

	if err != nil {
		return "", err
	}

	if status != "active" ||
		!eligible(role, family) {
		return "", ErrInvalidInput
	}

	var tier string

	err = tx.QueryRowContext(ctx, `
        SELECT sp.subscription_tier
        FROM user_subscriptions us
        JOIN subscription_plans sp
          ON sp.id = us.plan_id
        WHERE us.user_id = $1
          AND sp.role_type = $2
          AND sp.plan_type = $3
          AND sp.subscription_tier IN ('standard','premium')
          AND us.status = 'active'
          AND us.current_period_end > (NOW() AT TIME ZONE 'UTC')
          AND (
              us.cancel_at IS NULL
              OR us.cancel_at > (NOW() AT TIME ZONE 'UTC')
          )
        ORDER BY
            CASE sp.subscription_tier
                WHEN 'premium' THEN 0
                ELSE 1
            END
        LIMIT 1
        FOR SHARE OF us, sp
    `, ownerID, role, family).Scan(&tier)

	if err == nil {
		return tier, nil
	}

	if !errors.Is(err, sql.ErrNoRows) {
		return "", err
	}

	repo := NewTransactionalSQLRepository(tx)

	promotional, err := repo.commercialLaunchAllowance(
		ctx,
		ownerID,
		role == "company",
	)

	if err != nil {
		return "", err
	}

	if promotional {
		return "standard", nil
	}

	return "free", nil
}

func passportMediaEligibleFamily(role, family string) bool {
	switch role {
	case "cleaner":
		return family == "solo" ||
			family == "duo" ||
			family == "small_team"
	case "company":
		return family == "company"
	default:
		return false
	}
}
