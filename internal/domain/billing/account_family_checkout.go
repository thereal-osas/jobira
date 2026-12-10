package billing

import (
	"context"
	"database/sql"
	"errors"

	"github.com/rodrigueghenda/jobira/internal/domain/commercialpolicy"
)

type checkoutFamilyAuthorizer interface {
	AuthorizeCheckoutFamily(
		ctx context.Context,
		userID uint,
		planID uint,
	) error
}

func (r *SQLRepository) AuthorizeCheckoutFamily(
	ctx context.Context,
	userID uint,
	planID uint,
) error {
	if userID == 0 || planID == 0 {
		return ErrIncompatibleSubscriptionFamily
	}

	var role, family, planRole, planFamily string

	err := r.db.QueryRowContext(ctx, `
        SELECT
            u.role,
            COALESCE(u.account_family, ''),
            sp.role_type,
            sp.plan_type
        FROM users u
        JOIN subscription_plans sp
          ON sp.id = $2
         AND sp.is_active = true
        WHERE u.id = $1
          AND u.account_status = 'active'
    `, userID, planID).Scan(
		&role,
		&family,
		&planRole,
		&planFamily,
	)

	if errors.Is(err, sql.ErrNoRows) {
		return ErrIncompatibleSubscriptionFamily
	}

	if err != nil {
		return err
	}

	if !commercialpolicy.SameFamilyChange(
		role,
		commercialpolicy.Family(family),
		planRole,
		commercialpolicy.Family(planFamily),
	) {
		return ErrIncompatibleSubscriptionFamily
	}

	return nil
}

func authorizeCheckoutAccount(
	ctx context.Context,
	repo Repository,
	userID uint,
	planID uint,
) error {
	authorizer, ok := repo.(checkoutFamilyAuthorizer)
	if !ok {
		return ErrIncompatibleSubscriptionFamily
	}

	return authorizer.AuthorizeCheckoutFamily(
		ctx, userID, planID,
	)
}
