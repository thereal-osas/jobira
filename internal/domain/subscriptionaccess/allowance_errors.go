package subscriptionaccess

func classifyApplicationAllowance(
	status *CleanerAccessStatus,
) error {
	if status == nil {
		return ErrAccessNotFound
	}

	if status.ApplicationCount < 0 ||
		status.ApplicationsToday < 0 {
		return ErrAccessNotFound
	}

	if status.CanApply {
		return nil
	}

	if !status.Premium &&
		!status.TrialActive &&
		status.FreeApplicationLimit > 0 &&
		status.ApplicationCount >= status.FreeApplicationLimit {
		return ErrApplicationLimitReached
	}

	if !status.Premium &&
		(status.DailyApplicationLimit <= 0 ||
			status.ApplicationsToday >= status.DailyApplicationLimit) {
		return ErrDailyApplicationLimit
	}

	return ErrApplicationLimitReached
}
