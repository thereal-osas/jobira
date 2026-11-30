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
		return subscription.TrialEndsAt != nil &&
			subscription.TrialEndsAt.After(now)

	default:
		return false
	}
}
