package companyaccounts

func commercialMemberConsumesSeat(
	family string,
	role string,
	status string,
) bool {
	if status != "active" {
		return false
	}

	switch family {
	case "company":
		return role == "cleaner" || role == "admin"
	case "duo":
		return role == "owner" || role == "cleaner"
	case "small_team":
		return role == "cleaner"
	default:
		return false
	}
}

func commercialMemberNeedsSeat(
	family string,
	currentRole string,
	currentStatus string,
	nextRole string,
	nextStatus string,
) bool {
	return !commercialMemberConsumesSeat(
		family, currentRole, currentStatus,
	) && commercialMemberConsumesSeat(
		family, nextRole, nextStatus,
	)
}

func commercialSeatRemaining(limit, used int) int {
	if limit <= 0 || used < 0 || used >= limit {
		return 0
	}

	return limit - used
}
