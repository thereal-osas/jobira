package subscriptionaccess

func classifyApplicationAllowance(
	status *CleanerAccessStatus,
) error {
	if status == nil {
		return ErrAccessNotFound
	}

	if status.ApplicationCount < 0 ||
		status.ApplicationsToday < 0 ||
		status.FreeApplicationsUsed < 0 {
		return ErrAccessNotFound
	}

	if status.CanApply && cleanerApplicationAllowed(status) {
		return nil
	}

	return ErrApplicationLimitReached
}
