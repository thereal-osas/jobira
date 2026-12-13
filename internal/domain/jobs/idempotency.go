package jobs

func sameOptionalUint(a, b *uint) bool {
	if a == nil || b == nil {
		return a == nil && b == nil
	}
	return *a == *b
}

func sameJobRequest(job *Job, req CreateJobRequest) bool {
	if job == nil {
		return false
	}

	return normalizedVacancyCount(job.VacancyCount) ==
		normalizedVacancyCount(req.VacancyCount) &&
		sameOptionalUint(job.CompanyID, req.CompanyID) &&
		sameOptionalUint(job.PropertyID, req.PropertyID) &&
		sameOptionalUint(job.RepostedFromJobID, req.RepostedFromJobID) &&
		job.Title == req.Title &&
		job.Description == req.Description &&
		job.Location == req.Location &&
		job.JobType == req.JobType &&
		job.ListingType == req.ListingType &&
		job.JobPurpose == req.JobPurpose &&
		job.RequiresRightToWork == req.RequiresRightToWork &&
		job.Budget == req.Budget
}
