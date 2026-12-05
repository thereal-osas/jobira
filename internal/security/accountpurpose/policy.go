package accountpurpose

import "github.com/rodrigueghenda/jobira/internal/domain/commercialpolicy"

const (
	Solo           = string(commercialpolicy.Solo)
	Duo            = string(commercialpolicy.Duo)
	SmallTeam      = string(commercialpolicy.SmallTeam)
	Company        = string(commercialpolicy.Company)
	Recruiter      = string(commercialpolicy.Recruiter)
	Household      = string(commercialpolicy.Household)
	BusinessClient = string(commercialpolicy.BusinessClient)
)

func ValidFamily(family string) bool {
	return commercialpolicy.ValidFamily(
		commercialpolicy.Family(family),
	)
}

func CanPurchasePlan(family, planFamily string) bool {
	return ValidFamily(family) &&
		ValidFamily(planFamily) &&
		family == planFamily
}

func CanApply(family string) bool {
	return commercialpolicy.CanApplyForCleaningJobs(
		commercialpolicy.Family(family),
	)
}

func CanPostCleaning(family string) bool {
	return commercialpolicy.IsClientFamily(
		commercialpolicy.Family(family),
	)
}

func CanRecruit(family string) bool {
	return commercialpolicy.CanRecruit(
		commercialpolicy.Family(family),
	)
}

func CanUsePropertyType(family, propertyType string) bool {
	switch family {
	case Household:
		return propertyType == "house" ||
			propertyType == "flat"
	case BusinessClient:
		switch propertyType {
		case "house", "flat", "airbnb",
			"office", "commercial", "other":
			return true
		}
	}

	return false
}
