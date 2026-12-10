package jobs

func authorizePropertyPurposeMatch(
	jobPurpose string,
	propertyPurpose string,
) error {
	switch jobPurpose {
	case "personal_cleaning",
		"rental_cleaning",
		"airbnb_cleaning",
		"commercial_cleaning":

		if jobPurpose != propertyPurpose {
			return ErrForbidden
		}

		return nil

	default:
		return ErrForbidden
	}
}
