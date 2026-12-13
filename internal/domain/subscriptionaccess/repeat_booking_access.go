package subscriptionaccess

import (
	"context"
	"database/sql"
	"errors"
)

func CanUseRepeatBookingInTransaction(
	ctx context.Context,
	tx *sql.Tx,
	userID uint,
) (bool, error) {
	if tx == nil || userID == 0 {
		return false, ErrInvalidInput
	}

	if err := ctx.Err(); err != nil {
		return false, err
	}

	var activeUserID uint

	err := tx.QueryRowContext(ctx, `
        SELECT id
        FROM users
        WHERE id = $1
          AND account_status = 'active'
        FOR SHARE
    `, userID).Scan(&activeUserID)

	if errors.Is(err, sql.ErrNoRows) {
		return false, nil
	}

	if err != nil {
		return false, err
	}

	var planID uint

	err = tx.QueryRowContext(ctx, `
        SELECT sp.id
        FROM user_subscriptions us
        JOIN subscription_plans sp ON sp.id = us.plan_id
        JOIN users account_holder ON account_holder.id = us.user_id
        WHERE us.user_id = $1
          AND account_holder.account_status = 'active'
          AND sp.role_type = account_holder.role
          AND sp.plan_type = account_holder.account_family
          AND sp.subscription_tier IN ('standard', 'premium')
          AND (`+effectiveSubscriptionStatusSQL+`) = 'active'
          AND (`+postingPaidAccessSQL+`)
        ORDER BY sp.id
        LIMIT 1
        FOR SHARE OF us, sp
    `, userID).Scan(&planID)

	if err == nil {
		return true, nil
	}

	if !errors.Is(err, sql.ErrNoRows) {
		return false, err
	}

	repo := NewTransactionalSQLRepository(tx)

	return repo.commercialLaunchAllowance(ctx, userID, true)
}
