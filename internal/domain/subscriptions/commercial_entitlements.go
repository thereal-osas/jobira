package subscriptions

const (
	SubscriptionTierLegacy   = "legacy"
	SubscriptionTierStandard = "standard"
	SubscriptionTierPremium  = "premium"
)

func applyCommercialEntitlements(
	entitlements *Entitlements,
	plan *SubscriptionPlan,
	hasAccess bool,
) {
	if entitlements == nil || plan == nil {
		return
	}

	entitlements.UnlimitedApplications = false
	entitlements.UnlimitedJobPosting = false
	entitlements.LeaderboardEnabled = false
	entitlements.JobRadarEnabled = false

	if !hasAccess {
		return
	}

	switch plan.SubscriptionTier {
	case SubscriptionTierStandard, SubscriptionTierPremium:
	default:
		return
	}

	switch plan.PlanType {
	case PlanTypeSolo, PlanTypeDuo, PlanTypeSmallTeam:
		if plan.RoleType != "cleaner" {
			return
		}

		entitlements.UnlimitedApplications =
			entitlements.CanApply

		entitlements.LeaderboardEnabled = true

		// Solo feature allocation is explicitly approved.
		entitlements.JobRadarEnabled =
			plan.PlanType == PlanTypeSolo

	case PlanTypeCompany:
		if plan.RoleType != "company" {
			return
		}

		entitlements.UnlimitedApplications =
			entitlements.CanApply

		entitlements.UnlimitedJobPosting =
			entitlements.CanPostJob

		entitlements.LeaderboardEnabled = true

	case PlanTyepRecruiter:
		if plan.RoleType != "recruiter" {
			return
		}

		entitlements.UnlimitedJobPosting =
			entitlements.CanPostJob

	case PlanTyepHousehold, PlanTypeBusinessClient:
		if plan.RoleType != "client" {
			return
		}

		entitlements.UnlimitedJobPosting =
			entitlements.CanPostJob
	}
}
