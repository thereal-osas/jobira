package jobalerts

import (
	"strings"

	"github.com/rodrigueghenda/jobira/internal/domain/jobs"
)

// MatchesJob checks whether an active alert matches a published job.
// Account eligibility is checked separately by the repository.
func MatchesJob(alert JobAlert, job jobs.Job) bool {
	if !alert.IsActive || job.Status != jobs.StatusOpen {
		return false
	}

	if alert.UserID == 0 || alert.UserID == job.ClientID {
		return false
	}

	if !matchesAlertText(alert.JobType, job.JobType) {
		return false
	}

	if !matchesAlertLocation(alert.Location, job.Location) {
		return false
	}

	// A zero budget currently represents an unspecified amount.
	// Do not exclude negotiable jobs solely on that basis.
	if alert.MinimumBudget > 0 &&
		job.Budget > 0 &&
		job.Budget < alert.MinimumBudget {
		return false
	}

	return true
}

func matchesAlertText(expected, actual string) bool {
	expected = normalizeAlertText(expected)
	actual = normalizeAlertText(actual)

	return expected != "" && expected == actual
}

func matchesAlertLocation(expected, actual string) bool {
	expected = normalizeAlertText(expected)
	actual = normalizeAlertText(actual)

	if expected == "" || actual == "" {
		return false
	}

	if expected == actual {
		return true
	}

	if containsAlertToken(actual, expected) {
		return true
	}

	return strings.Contains(actual, expected) ||
		strings.Contains(expected, actual)
}

func normalizeAlertText(value string) string {
	return strings.Join(
		strings.Fields(strings.ToLower(strings.TrimSpace(value))),
		" ",
	)
}

func containsAlertToken(value, token string) bool {
	for _, field := range strings.Fields(value) {
		if field == token {
			return true
		}
	}

	return false
}
