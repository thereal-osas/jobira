package jobs

func normalizedVacancyCount(count int) int {
	if count == 0 {
		return 1
	}
	return count
}

func remainingVacancyCount(capacity, filled int) int {
	remaining := normalizedVacancyCount(capacity) - filled
	if remaining < 0 {
		return 0
	}
	return remaining
}
