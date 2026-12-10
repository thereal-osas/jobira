package jobs

import "strings"

// IsRecruitmentListing identifies listings that may lead
// to a recruitment hire rather than a cleaning shift.
//
// Eligibility alone must never award XP. A separate,
// verified hiring outcome is required.
func IsRecruitmentListing(listingType string) bool {
	return strings.EqualFold(
		strings.TrimSpace(listingType),
		"job",
	)
}
