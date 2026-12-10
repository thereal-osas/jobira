package propertyprofiles

import "github.com/rodrigueghenda/jobira/internal/domain/commercialpolicy"

func ValidPropertyPurpose(purpose, propertyType string) bool {
	switch purpose {
	case "personal_cleaning",
		"rental_cleaning",
		"airbnb_cleaning",
		"commercial_cleaning":
	default:
		return false
	}

	switch propertyType {
	case "house", "flat":
		return true
	case "airbnb":
		return purpose == "airbnb_cleaning"
	case "office", "commercial":
		return purpose == "commercial_cleaning"
	case "other":
		return purpose != "personal_cleaning"
	default:
		return false
	}
}

func CanManagePropertyPurpose(
	family, purpose, propertyType string,
) bool {
	if !ValidPropertyPurpose(purpose, propertyType) {
		return false
	}

	return commercialpolicy.CanPublishJobPurpose(
		family,
		commercialpolicy.JobPurpose(purpose),
	)
}
