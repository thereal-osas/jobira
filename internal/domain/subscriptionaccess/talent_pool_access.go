package subscriptionaccess

import (
	"context"
	"database/sql"
	"errors"
)

const (
	TalentPoolStandardCapacity = 15
	TalentPoolPremiumCapacity  = 50
)

type TalentPoolAccess struct {
	Tier            string
	Capacity        int
	BulkInvitations bool
}

func ResolveTalentPoolAccess(tier string) TalentPoolAccess {
	switch tier {
	case "standard":
		return TalentPoolAccess{
			Tier:     "standard",
			Capacity: TalentPoolStandardCapacity,
		}
	case "premium":
		return TalentPoolAccess{
			Tier:            "premium",
			Capacity:        TalentPoolPremiumCapacity,
			BulkInvitations: true,
		}
	default:
		return TalentPoolAccess{Tier: "free"}
	}
}

func GetTalentPoolAccessInTransaction(
	ctx context.Context,
	tx *sql.Tx,
	ownerID uint,
) (TalentPoolAccess, error) {
	if tx == nil || ownerID == 0 {
		return TalentPoolAccess{}, ErrInvalidInput
	}

	var tier string

	err := tx.QueryRowContext(ctx, `
        SELECT sp.subscription_tier
        FROM user_subscriptions us
        JOIN subscription_plans sp ON sp.id=us.plan_id
        JOIN users u ON u.id=us.user_id
        WHERE us.user_id=$1
          AND u.role='company'
          AND u.account_family='company'
          AND u.account_status='active'
          AND sp.role_type='company'
          AND sp.plan_type='company'
          AND sp.subscription_tier IN ('standard','premium')
          AND us.status='active'
          AND us.current_period_end > (NOW() AT TIME ZONE 'UTC')
          AND (
              us.cancel_at IS NULL
              OR us.cancel_at > (NOW() AT TIME ZONE 'UTC')
          )
        ORDER BY
            CASE sp.subscription_tier
                WHEN 'premium' THEN 2
                ELSE 1
            END DESC
        LIMIT 1
        FOR SHARE OF us,sp
    `, ownerID).Scan(&tier)

	if err == nil {
		return ResolveTalentPoolAccess(tier), nil
	}

	if !errors.Is(err, sql.ErrNoRows) {
		return TalentPoolAccess{}, err
	}

	repo := NewTransactionalSQLRepository(tx)

	promotional, err := repo.commercialLaunchAllowance(
		ctx, ownerID, true,
	)

	if err != nil {
		return TalentPoolAccess{}, err
	}

	if promotional {
		return ResolveTalentPoolAccess("standard"), nil
	}

	return ResolveTalentPoolAccess("free"), nil
}

type CleanerTalentPoolAccess struct {
	Tier     string
	Eligible bool
}

func ResolveCleanerTalentPoolAccess(tier string) CleanerTalentPoolAccess {
	switch tier {
	case "standard", "premium":
		return CleanerTalentPoolAccess{
			Tier:     tier,
			Eligible: true,
		}
	default:
		return CleanerTalentPoolAccess{Tier: "free"}
	}
}

func GetCleanerTalentPoolAccessInTransaction(
	ctx context.Context,
	tx *sql.Tx,
	cleanerID uint,
) (CleanerTalentPoolAccess, error) {
	if tx == nil || cleanerID == 0 {
		return CleanerTalentPoolAccess{}, ErrInvalidInput
	}

	var tier string

	err := tx.QueryRowContext(ctx, `
        SELECT sp.subscription_tier
        FROM user_subscriptions us
        JOIN subscription_plans sp ON sp.id=us.plan_id
        JOIN users u ON u.id=us.user_id
        WHERE us.user_id=$1
          AND u.role='cleaner'
          AND u.account_family IN ('solo','duo','small_team')
          AND u.account_status='active'
          AND sp.role_type='cleaner'
          AND sp.plan_type=u.account_family
          AND sp.subscription_tier IN ('standard','premium')
          AND us.status='active'
          AND us.current_period_end > (NOW() AT TIME ZONE 'UTC')
          AND (
              us.cancel_at IS NULL
              OR us.cancel_at > (NOW() AT TIME ZONE 'UTC')
          )
        ORDER BY
            CASE sp.subscription_tier
                WHEN 'premium' THEN 2
                ELSE 1
            END DESC
        LIMIT 1
        FOR SHARE OF us,sp
    `, cleanerID).Scan(&tier)

	if err == nil {
		return ResolveCleanerTalentPoolAccess(tier), nil
	}

	if !errors.Is(err, sql.ErrNoRows) {
		return CleanerTalentPoolAccess{}, err
	}

	repo := NewTransactionalSQLRepository(tx)

	promotional, err := repo.commercialLaunchAllowance(
		ctx, cleanerID, false,
	)

	if err != nil {
		return CleanerTalentPoolAccess{}, err
	}

	if promotional {
		return ResolveCleanerTalentPoolAccess("standard"), nil
	}

	return ResolveCleanerTalentPoolAccess("free"), nil
}
