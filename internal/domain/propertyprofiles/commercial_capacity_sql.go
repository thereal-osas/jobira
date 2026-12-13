package propertyprofiles

import (
	"context"
	"database/sql"
	"errors"
	"time"

	"github.com/rodrigueghenda/jobira/internal/domain/commercialpolicy"
)

func enforceTransactionalPropertyCapacity(
	ctx context.Context,
	tx *sql.Tx,
	property *Property,
) error {
	if property == nil || property.OwnerUserID == 0 {
		return ErrInvalidInput
	}

	var role, family, status string

	err := tx.QueryRowContext(ctx, `
        SELECT role,
               COALESCE(account_family, ''),
               account_status
        FROM users
        WHERE id = $1
        FOR UPDATE
    `, property.OwnerUserID).Scan(
		&role, &family, &status,
	)

	if errors.Is(err, sql.ErrNoRows) {
		return ErrForbidden
	}

	if err != nil {
		return err
	}

	if !validPropertyIdentity(
		role,
		family,
		status,
		property.CompanyID != nil,
	) {
		return ErrForbidden
	}

	if !CanManagePropertyPurpose(
		family,
		property.PropertyPurpose,
		property.PropertyType,
	) {
		return ErrForbidden
	}

	if family == "company" {
		return nil
	}

	var tier string
	var paid bool

	err = tx.QueryRowContext(ctx, `
        SELECT sp.subscription_tier,
               TRUE
        FROM user_subscriptions us
        JOIN subscription_plans sp
          ON sp.id = us.plan_id
        WHERE us.user_id = $1
          AND sp.plan_type = $2
          AND sp.role_type = 'client'
          AND us.status = 'active'
          AND us.current_period_end > NOW()
          AND (
              us.cancel_at IS NULL
              OR us.cancel_at > NOW()
          )
          AND sp.subscription_tier IN (
              'standard', 'premium'
          )
        ORDER BY us.updated_at DESC
        LIMIT 1
        FOR SHARE OF us, sp
    `, property.OwnerUserID, family).Scan(
		&tier, &paid,
	)

	if errors.Is(err, sql.ErrNoRows) {
		tier = ""
		paid = false
	} else if err != nil {
		return err
	}

	if !paid {
		promotional, promoErr := transactionalPromotionalPropertyAccess(
			ctx,
			tx,
			property.OwnerUserID,
			role,
			family,
			status,
		)

		if promoErr != nil {
			return promoErr
		}

		if promotional {
			tier = "standard"
		}

		capacity, capacityErr := resolveEffectivePropertyCapacity(
			family,
			tier,
			false,
			promotional,
		)

		if capacityErr != nil {
			return capacityErr
		}

		var activeProperties int

		countErr := tx.QueryRowContext(ctx, `
            SELECT COUNT(*)
            FROM property_profiles
            WHERE owner_user_id = $1
              AND company_id IS NULL
              AND is_active = TRUE
        `, property.OwnerUserID).Scan(&activeProperties)

		if countErr != nil {
			return countErr
		}

		return enforceCommercialPropertyCapacity(
			capacity,
			activeProperties,
		)
	}

	capacity, err := resolveCommercialPropertyCapacity(
		family,
		tier,
		paid,
	)

	if err != nil {
		return err
	}

	var activeProperties int

	err = tx.QueryRowContext(ctx, `
        SELECT COUNT(*)
        FROM property_profiles
        WHERE owner_user_id = $1
          AND company_id IS NULL
          AND is_active = TRUE
    `, property.OwnerUserID).Scan(
		&activeProperties,
	)

	if err != nil {
		return err
	}

	return enforceCommercialPropertyCapacity(
		capacity,
		activeProperties,
	)
}

func resolveEffectivePropertyCapacity(
	family string,
	tier string,
	paid bool,
	promotional bool,
) (commercialPropertyCapacity, error) {
	if paid {
		return resolveCommercialPropertyCapacity(
			family, tier, true,
		)
	}

	if promotional {
		if family != "household" &&
			family != "business_client" {
			return commercialPropertyCapacity{}, ErrForbidden
		}

		return resolveCommercialPropertyCapacity(
			family, "standard", true,
		)
	}

	return resolveCommercialPropertyCapacity(
		family, "", false,
	)
}

func transactionalPromotionalPropertyAccess(
	ctx context.Context,
	tx *sql.Tx,
	userID uint,
	role string,
	family string,
	status string,
) (bool, error) {
	if userID == 0 ||
		role != "client" ||
		status != "active" ||
		(family != "household" &&
			family != "business_client") {
		return false, nil
	}

	var enabled bool
	var started sql.NullTime
	var now time.Time

	err := tx.QueryRowContext(ctx, `
        SELECT
            pas.launch_grace_enabled,
            pas.launch_grace_started_at,
            NOW() AT TIME ZONE 'UTC'
        FROM platform_access_settings pas
        JOIN subscription_plans sp
          ON sp.plan_type = $2
         AND sp.role_type = 'client'
         AND sp.subscription_tier = 'standard'
         AND sp.billing_interval = 'monthly'
         AND sp.is_active = TRUE
        WHERE pas.id = (
            SELECT MAX(id)
            FROM platform_access_settings
        )
        AND NOT EXISTS (
            SELECT 1
            FROM user_subscriptions us
            JOIN subscription_plans existing
              ON existing.id = us.plan_id
            WHERE us.user_id = $1
              AND existing.plan_type = $2
              AND existing.role_type = 'client'
              AND us.status = 'active'
              AND us.current_period_end > NOW()
              AND (
                  us.cancel_at IS NULL
                  OR us.cancel_at > NOW()
              )
        )
        FOR SHARE OF pas, sp
    `, userID, family).Scan(
		&enabled,
		&started,
		&now,
	)

	if errors.Is(err, sql.ErrNoRows) {
		return false, nil
	}

	if err != nil {
		return false, err
	}

	if !started.Valid {
		return false, nil
	}

	phase := commercialpolicy.ResolvePromotionalPhase(
		enabled,
		started.Time,
		now,
	)

	access := commercialpolicy.ResolvePromotionalStandardAccess(
		role,
		family,
		status,
		phase,
		true,
		false,
	)

	return access.Granted, nil
}
