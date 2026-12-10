package subscriptionaccess

// launchApplicationAllowed grants promotional application
// access without consuming permanent free allowances.
func launchApplicationAllowed(status *CleanerAccessStatus) bool {
	return status != nil &&
		status.LaunchGraceActive &&
		status.ApplicationCount >= 0 &&
		status.ApplicationsToday >= 0 &&
		status.FreeApplicationsUsed >= 0
}

// launchPostingAllowed grants promotional posting access
// independently of legacy daily and lifetime limits.
func launchPostingAllowed(status *ClientAccessStatus) bool {
	return status != nil &&
		status.LaunchGraceActive &&
		status.JobPostCount >= 0 &&
		status.JobsPostedToday >= 0 &&
		status.FreeJobPostsUsed >= 0
}
