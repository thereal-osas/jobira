package billing

import "errors"

var ErrIncompatibleSubscriptionFamily = errors.New(
	"incompatible subscription family",
)

func validSubscriptionFamily(roleType, planType string) bool {
	switch roleType {
	case "cleaner":
		return planType == "solo" ||
			planType == "duo" ||
			planType == "small_team"

	case "client":
		return planType == "household" || planType == "business_client"

	case "company":
		return planType == "company"

	case "recruiter":
		return planType == "recruiter"

	default:
		return false
	}
}

func validateSubscriptionFamilyChange(
	currentRole string,
	currentPlanType string,
	requestedRole string,
	requestedPlanType string,
) error {
	if !validSubscriptionFamily(
		currentRole,
		currentPlanType,
	) {
		return ErrIncompatibleSubscriptionFamily
	}

	if !validSubscriptionFamily(
		requestedRole,
		requestedPlanType,
	) {
		return ErrIncompatibleSubscriptionFamily
	}

	if currentRole != requestedRole ||
		currentPlanType != requestedPlanType {
		return ErrIncompatibleSubscriptionFamily
	}

	return nil
}
