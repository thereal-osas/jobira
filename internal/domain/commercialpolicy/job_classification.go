package commercialpolicy

// ValidateJobClassification prevents a declared purpose from
// contradicting the listing category or property type.
func ValidateJobClassification(
	family string,
	purpose JobPurpose,
	listingType string,
	jobType string,
	propertyType string,
) bool {
	if !CanPublishJobPurpose(family, purpose) {
		return false
	}

	if purpose == PurposeRecruitment {
		return listingType == "job" &&
			propertyType == ""
	}

	if listingType != "shift" {
		return false
	}

	switch propertyType {
	case "", "house", "flat":
	case "airbnb":
		if purpose != PurposeAirbnbCleaning {
			return false
		}
	case "office", "commercial":
		if purpose != PurposeCommercialCleaning {
			return false
		}
	case "other":
		if family == "household" {
			return false
		}
	default:
		return false
	}

	switch jobType {
	case "domestic", "deep_clean", "end_of_tenancy":
		return purpose == PurposePersonalCleaning ||
			purpose == PurposeRentalCleaning ||
			purpose == PurposeAirbnbCleaning ||
			purpose == PurposeCommercialCleaning

	case "airbnb":
		return purpose == PurposeAirbnbCleaning

	case "commercial":
		return purpose == PurposeCommercialCleaning

	default:
		return false
	}
}
