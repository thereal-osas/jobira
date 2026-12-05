package commercialpolicy

import (
	"errors"
	"time"
)

var ErrInvalidLaunchPrice = errors.New(
	"invalid commercial launch price",
)

type LaunchSubscriptionPricing struct {
	BillingInterval     string
	Phase               PromotionalPhase
	BasePricePence      int64
	DiscountPercentage  int
	DiscountAmountPence int64
	PayablePricePence   int64
	DiscountEndsAt      *time.Time
}

func ResolveLaunchSubscriptionPricing(
	enabled bool,
	launchStart time.Time,
	now time.Time,
	billingInterval string,
	subscriptionTier string,
	basePricePence int64,
) (LaunchSubscriptionPricing, error) {
	var result LaunchSubscriptionPricing

	if basePricePence <= 0 ||
		basePricePence > 2147483647 ||
		now.IsZero() {
		return result, ErrInvalidLaunchPrice
	}

	if billingInterval != "monthly" &&
		billingInterval != "annual" {
		return result, ErrInvalidLaunchPrice
	}

	if subscriptionTier != "standard" &&
		subscriptionTier != "premium" {
		return result, ErrInvalidLaunchPrice
	}

	result.Phase = ResolvePromotionalPhase(
		enabled,
		launchStart,
		now,
	)

	result.BillingInterval = billingInterval
	result.BasePricePence = basePricePence
	result.PayablePricePence = basePricePence

	if billingInterval != "monthly" ||
		result.Phase != PromotionDiscounted {
		return result, nil
	}

	percentage := LaunchDiscountPercentage(
		result.Phase,
	)

	if percentage != 20 {
		return LaunchSubscriptionPricing{},
			ErrInvalidLaunchPrice
	}

	// Round the discount to the nearest penny.
	discount := (basePricePence*int64(percentage) + 50) / 100

	expiry := launchStart.UTC().AddDate(0, 4, 0)

	result.DiscountPercentage = percentage
	result.DiscountAmountPence = discount
	result.PayablePricePence = basePricePence - discount
	result.DiscountEndsAt = &expiry

	return result, nil
}
