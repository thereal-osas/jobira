package billing

import (
	"context"
	"database/sql"
	"errors"
	"time"

	"github.com/rodrigueghenda/jobira/internal/domain/commercialpolicy"
)

type launchCheckoutPricingReader interface {
	GetLaunchCheckoutPricing(
		context.Context,
		uint,
		uint,
	) (commercialpolicy.LaunchSubscriptionPricing, error)
}

func (r *SQLRepository) GetLaunchCheckoutPricing(
	ctx context.Context,
	userID uint,
	planID uint,
) (commercialpolicy.LaunchSubscriptionPricing, error) {
	var result commercialpolicy.LaunchSubscriptionPricing

	if userID == 0 || planID == 0 {
		return result, ErrInvalidInput
	}

	var enabled bool
	var started sql.NullTime
	var now time.Time
	var interval, tier string
	var amount int64

	err := r.db.QueryRowContext(ctx, `
        SELECT
            COALESCE(pas.launch_grace_enabled, false),
            pas.launch_grace_started_at,
            NOW() AT TIME ZONE 'UTC',
            sp.billing_interval,
            sp.subscription_tier,
            sp.price_pence
        FROM users u
        JOIN subscription_plans sp
          ON sp.id = $2
         AND sp.role_type = u.role
         AND sp.plan_type = u.account_family
         AND sp.is_active = true
        LEFT JOIN LATERAL (
            SELECT
                launch_grace_enabled,
                launch_grace_started_at
            FROM platform_access_settings
            ORDER BY id DESC
            LIMIT 1
        ) pas ON TRUE
        WHERE u.id = $1
          AND u.account_status = 'active'
    `, userID, planID).Scan(
		&enabled,
		&started,
		&now,
		&interval,
		&tier,
		&amount,
	)

	if errors.Is(err, sql.ErrNoRows) {
		return result, ErrInvalidInput
	}

	if err != nil {
		return result, err
	}

	return resolveCatalogueLaunchPricing(
		enabled,
		started.Time,
		now,
		interval,
		tier,
		amount,
	)
}

func resolveCatalogueLaunchPricing(
	enabled bool,
	started time.Time,
	now time.Time,
	interval string,
	tier string,
	amount int64,
) (commercialpolicy.LaunchSubscriptionPricing, error) {
	if tier == "legacy" {
		if amount <= 0 {
			return commercialpolicy.LaunchSubscriptionPricing{},
				ErrInvalidInput
		}

		return commercialpolicy.LaunchSubscriptionPricing{
			BillingInterval: interval,
			Phase: commercialpolicy.ResolvePromotionalPhase(
				enabled, started, now,
			),
			BasePricePence:    amount,
			PayablePricePence: amount,
		}, nil
	}

	return commercialpolicy.ResolveLaunchSubscriptionPricing(
		enabled,
		started,
		now,
		interval,
		tier,
		amount,
	)
}

var ErrLaunchDiscountNotReady = errors.New(
	"promotional checkout temporarily unavailable",
)

func validateLaunchCheckoutRelease(
	pricing commercialpolicy.LaunchSubscriptionPricing,
) error {
	if pricing.DiscountPercentage != 0 ||
		pricing.DiscountAmountPence != 0 ||
		pricing.DiscountEndsAt != nil ||
		pricing.PayablePricePence != pricing.BasePricePence {
		return ErrLaunchDiscountNotReady
	}

	if pricing.BasePricePence <= 0 {
		return ErrInvalidInput
	}

	return nil
}
