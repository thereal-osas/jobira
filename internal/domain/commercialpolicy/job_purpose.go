package commercialpolicy

type JobPurpose string

const (
	PurposePersonalCleaning   JobPurpose = "personal_cleaning"
	PurposeRentalCleaning     JobPurpose = "rental_cleaning"
	PurposeAirbnbCleaning     JobPurpose = "airbnb_cleaning"
	PurposeCommercialCleaning JobPurpose = "commercial_cleaning"
	PurposeRecruitment        JobPurpose = "recruitment"
)

func CanPublishJobPurpose(family string, purpose JobPurpose) bool {
	switch family {
	case "household":
		return purpose == PurposePersonalCleaning

	case "business_client":
		switch purpose {
		case PurposePersonalCleaning,
			PurposeRentalCleaning,
			PurposeAirbnbCleaning,
			PurposeCommercialCleaning:
			return true
		}

	case "company":
		switch purpose {
		case PurposePersonalCleaning,
			PurposeRentalCleaning,
			PurposeAirbnbCleaning,
			PurposeCommercialCleaning,
			PurposeRecruitment:
			return true
		}

	case "recruiter":
		return purpose == PurposeRecruitment
	}

	return false
}
