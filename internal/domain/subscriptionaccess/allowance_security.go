package subscriptionaccess

func cleanerApplicationAllowed(status *CleanerAccessStatus) bool {
	if status == nil {
		return false
	}

	if status.ApplicationCount < 0 ||
		status.ApplicationsToday < 0 {
		return false
	}

	if status.Premium {
		return paidAllowanceAvailable(
			status.ApplicationCount,
			status.PaidApplicationLimit,
		)
	}

	if status.DailyApplicationLimit <= 0 ||
		status.ApplicationsToday >= status.DailyApplicationLimit {
		return false
	}

	if status.TrialActive {
		return true
	}

	return status.FreeApplicationLimit > 0 &&
		status.ApplicationCount < status.FreeApplicationLimit
}
