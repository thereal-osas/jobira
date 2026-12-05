package commercialpolicy

type Family string

const (
	Solo           Family = "solo"
	Duo            Family = "duo"
	SmallTeam      Family = "small_team"
	Company        Family = "company"
	Recruiter      Family = "recruiter"
	Household      Family = "household"
	BusinessClient Family = "business_client"
)

func ValidFamily(family Family) bool {
	switch family {
	case Solo, Duo, SmallTeam, Company, Recruiter,
		Household, BusinessClient:
		return true
	default:
		return false
	}
}

func RoleType(family Family) string {
	switch family {
	case Solo, Duo, SmallTeam:
		return "cleaner"
	case Company:
		return "company"
	case Recruiter:
		return "recruiter"
	case Household, BusinessClient:
		return "client"
	default:
		return ""
	}
}

func ValidRoleFamily(role string, family Family) bool {
	expected := RoleType(family)
	return expected != "" && role == expected
}

func SameFamilyChange(
	currentRole string,
	currentFamily Family,
	requestedRole string,
	requestedFamily Family,
) bool {
	return ValidRoleFamily(currentRole, currentFamily) &&
		ValidRoleFamily(requestedRole, requestedFamily) &&
		currentRole == requestedRole &&
		currentFamily == requestedFamily
}

func IsClientFamily(family Family) bool {
	return family == Household || family == BusinessClient
}

func CanApplyForCleaningJobs(family Family) bool {
	switch family {
	case Solo, Duo, SmallTeam, Company:
		return true
	default:
		return false
	}
}

func CanRecruit(family Family) bool {
	return family == Company || family == Recruiter
}

func CanUseBusinessProperties(family Family) bool {
	return family == BusinessClient
}
