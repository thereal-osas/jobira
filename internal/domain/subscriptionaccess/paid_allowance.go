package subscriptionaccess

// paidAllowanceAvailable preserves the existing lifetime
// counter semantics without introducing a new reset policy.
func paidAllowanceAvailable(used, limit int) bool {
	return used >= 0 &&
		limit > 0 &&
		used < limit
}

func paidPostingAllowed(status *ClientAccessStatus) bool {
	if status == nil || !status.Premium {
		return false
	}

	if status.JobsPostedToday < 0 {
		return false
	}

	return paidAllowanceAvailable(
		status.JobPostCount,
		status.PaidJobPostLimit,
	)
}
