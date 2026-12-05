package subscriptions

import "time"

func eligibleEntitlementPlan(plan *SubscriptionPlan) bool {
	if plan == nil || plan.ID == 0 || !plan.IsActive {
		return false
	}

	switch plan.RoleType {
	case "cleaner":
		switch plan.PlanType {
		case "solo", "duo", "small_team":
			return true
		}
	case "company":
		return plan.PlanType == "company"
	case "recruiter":
		return plan.PlanType == "recruiter"
	case "client":
		return plan.PlanType == "household" || plan.PlanType == "business_client"
	}

	return false
}

// eligibleSubscriptionEntitlement distinguishes plan availability
// from access already purchased by an existing subscriber.
func eligibleSubscriptionEntitlement(
	subscription *UserSubscription,
	plan *SubscriptionPlan,
	now time.Time,
) bool {
	if !effectiveEntitlementAccess(subscription, now) {
		return false
	}

	if plan == nil || plan.ID == 0 {
		return false
	}

	if subscription.PlanID == nil ||
		*subscription.PlanID != plan.ID {
		return false
	}

	if plan.IsActive {
		return eligibleEntitlementPlan(plan)
	}

	// A withdrawn plan cannot grant trial access.
	// Existing paid access remains bounded by the paid period
	// and any effective cancellation deadline.
	if subscription.Status != "active" {
		return false
	}

	// Validate the family without changing the stored plan
	// or weakening the original plan eligibility helper.
	paidPlan := *plan
	paidPlan.IsActive = true

	return eligibleEntitlementPlan(&paidPlan)
}
