package billing

import (
	"context"
	"database/sql"
	"errors"
	"strings"
)

func ensureSubscriptionFamilyChange(
	ctx context.Context,
	tx *sql.Tx,
	userID uint,
	stripeSubscriptionID string,
	requestedPlanID uint,
) error {
	if tx == nil ||
		userID == 0 ||
		requestedPlanID == 0 ||
		strings.TrimSpace(stripeSubscriptionID) == "" {
		return ErrInvalidInput
	}

	var currentRole string
	var currentPlanType string
	var requestedRole string
	var requestedPlanType string

	err := tx.QueryRowContext(
		ctx,
		`
        SELECT
            COALESCE(current_plan.role_type, ''),
            COALESCE(current_plan.plan_type, ''),
            COALESCE(requested_plan.role_type, ''),
            COALESCE(requested_plan.plan_type, '')
        FROM user_subscriptions us
        JOIN subscription_plans current_plan
            ON current_plan.id = us.plan_id
        JOIN subscription_plans requested_plan
            ON requested_plan.id = $3
           AND requested_plan.is_active = true
        WHERE us.user_id = $1
          AND us.stripe_subscription_id = $2
        FOR SHARE OF current_plan, requested_plan
        `,
		userID,
		stripeSubscriptionID,
		requestedPlanID,
	).Scan(
		&currentRole,
		&currentPlanType,
		&requestedRole,
		&requestedPlanType,
	)

	if errors.Is(err, sql.ErrNoRows) {
		// Distinguish a missing subscription from an
		// existing subscription with an invalid plan.
		var exists bool

		err = tx.QueryRowContext(
			ctx,
			`
            SELECT EXISTS (
                SELECT 1
                FROM user_subscriptions
                WHERE user_id = $1
                  AND stripe_subscription_id = $2
            )
            `,
			userID,
			stripeSubscriptionID,
		).Scan(&exists)

		if err != nil {
			return err
		}

		if exists {
			return ErrIncompatibleSubscriptionFamily
		}

		return ErrSubscriptionNotFound
	}

	if err != nil {
		return err
	}

	return validateSubscriptionFamilyChange(
		currentRole,
		currentPlanType,
		requestedRole,
		requestedPlanType,
	)
}
