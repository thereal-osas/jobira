package subscriptionaccess

func cleanerApplicationAllowed(status *CleanerAccessStatus) bool {
	if status == nil {
		return false
	}

	if status.ApplicationCount < 0 ||
		status.ApplicationsToday < 0 ||
		status.FreeApplicationsUsed < 0 {
		return false
	}

	if status.Premium {
		return paidAllowanceAvailable(
			status.ApplicationCount,
			status.PaidApplicationLimit,
		)
	}

	if status.TrialActive || launchApplicationAllowed(status) {
		return true
	}

	return LifetimeAllowanceAvailable(
		status.FreeApplicationsUsed,
		status.FreeApplicationLimit,
	)
}
