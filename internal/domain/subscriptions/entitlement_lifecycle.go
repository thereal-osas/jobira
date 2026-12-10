package subscriptions

import "time"

func effectiveEntitlementAccess(
	subscription *UserSubscription,
	now time.Time,
) bool {
	if subscription == nil {
		return false
	}

	if subscription.CancelAt != nil &&
		!subscription.CancelAt.After(now) {
		return false
	}

	switch subscription.Status {
	case "active":
		return subscription.CurrentPeriodEnd != nil &&
			subscription.CurrentPeriodEnd.After(now)

	case "trial":
		return commercialSubscriptionTrialActive(
			subscription.TrialStartedAt,
			subscription.TrialEndsAt,
			now,
		)

	default:
		return false
	}
}

func commercialSubscriptionTrialActive(
	started time.Time,
	ends *time.Time,
	now time.Time,
) bool {
	if started.IsZero() || ends == nil || now.IsZero() {
		return false
	}

	if now.Before(started) || !ends.After(started) {
		return false
	}

	maximumEnd := started.UTC().Add(10 * 24 * time.Hour)

	return now.Before(*ends) && now.Before(maximumEnd)
}
