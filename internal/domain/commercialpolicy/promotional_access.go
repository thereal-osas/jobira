package commercialpolicy

import "time"

type PromotionalPhase string

const (
	PromotionInactive      PromotionalPhase = "inactive"
	PromotionFreeStandard  PromotionalPhase = "free_standard"
	PromotionDiscounted    PromotionalPhase = "discounted"
	PromotionNormalPricing PromotionalPhase = "normal_pricing"
)

// ResolvePromotionalPhase uses a fixed platform launch date.
// Individual account creation cannot restart the launch period.
func ResolvePromotionalPhase(
	enabled bool,
	launchStart time.Time,
	now time.Time,
) PromotionalPhase {
	if !enabled ||
		launchStart.IsZero() ||
		now.IsZero() ||
		now.Before(launchStart) {
		return PromotionInactive
	}

	launchStart = launchStart.UTC()
	now = now.UTC()

	if now.Before(launchStart.AddDate(0, 2, 0)) {
		return PromotionFreeStandard
	}

	if now.Before(launchStart.AddDate(0, 4, 0)) {
		return PromotionDiscounted
	}

	return PromotionNormalPricing
}

type PromotionalStandardAccess struct {
	Granted                  bool
	Family                   string
	Tier                     string
	UnlimitedApplications    bool
	UnlimitedJobPosting      bool
	LeaderboardEnabled       bool
	JobRadarEnabled          bool
	JobPulseEnabled          bool
	AnalyticsEnabled         bool
	PropertyLimit            int
	IncludedWorkspaceMembers int
}

// ResolvePromotionalStandardAccess does not create a paid
// subscription or authorize purchases of paid add-ons.
func ResolvePromotionalStandardAccess(
	role string,
	family string,
	accountStatus string,
	phase PromotionalPhase,
	standardAvailable bool,
	hasPaidAccess bool,
) PromotionalStandardAccess {
	var access PromotionalStandardAccess

	if accountStatus != "active" ||
		phase != PromotionFreeStandard ||
		!standardAvailable ||
		hasPaidAccess {
		return access
	}

	switch family {
	case "solo", "duo", "small_team":
		if role != "cleaner" {
			return access
		}

		access.UnlimitedApplications = true
		access.LeaderboardEnabled = true

		if family == "solo" {
			access.JobRadarEnabled = true
			access.JobPulseEnabled = true
			access.AnalyticsEnabled = true
		}

	case "company":
		if role != "company" {
			return access
		}

		access.UnlimitedApplications = true
		access.UnlimitedJobPosting = true
		access.LeaderboardEnabled = true
		access.IncludedWorkspaceMembers = 4

	case "recruiter":
		if role != "recruiter" {
			return access
		}

		access.UnlimitedJobPosting = true

	case "household":
		if role != "client" {
			return access
		}

		access.UnlimitedJobPosting = true
		access.PropertyLimit = 1

	case "business_client":
		if role != "client" {
			return access
		}

		access.UnlimitedJobPosting = true
		access.PropertyLimit = 5

	default:
		return access
	}

	access.Granted = true
	access.Family = family
	access.Tier = "standard"

	return access
}

// LaunchDiscountPercentage is a policy value, not proof
// that Stripe has applied or collected the correct amount.
func LaunchDiscountPercentage(phase PromotionalPhase) int {
	if phase == PromotionDiscounted {
		return 20
	}

	return 0
}
