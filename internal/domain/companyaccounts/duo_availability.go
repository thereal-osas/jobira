package companyaccounts

import (
	"sort"
	"time"
)

type DuoAvailabilityWindow struct {
	StartAt time.Time `json:"start_at"`
	EndAt   time.Time `json:"end_at"`
}

type DuoAvailabilityResult struct {
	PartnershipReady  bool                    `json:"partnership_ready"`
	JointlyAvailable  bool                    `json:"jointly_available"`
	AvailablePartners int                     `json:"available_partners"`
	RequiredPartners  int                     `json:"required_partners"`
	SharedWindows     []DuoAvailabilityWindow `json:"shared_windows"`
}

type DuoMatchResult struct {
	Eligible          bool   `json:"eligible"`
	AvailabilityScore int    `json:"availability_score"`
	Reason            string `json:"reason"`
}

func normalizeDuoWindows(
	windows []DuoAvailabilityWindow,
) []DuoAvailabilityWindow {
	result := make([]DuoAvailabilityWindow, 0, len(windows))

	for _, window := range windows {
		if window.StartAt.IsZero() ||
			!window.EndAt.After(window.StartAt) {
			continue
		}

		result = append(result, DuoAvailabilityWindow{
			StartAt: window.StartAt.UTC(),
			EndAt:   window.EndAt.UTC(),
		})
	}

	sort.Slice(result, func(i, j int) bool {
		return result[i].StartAt.Before(result[j].StartAt)
	})

	merged := make([]DuoAvailabilityWindow, 0, len(result))

	for _, window := range result {
		if len(merged) == 0 {
			merged = append(merged, window)
			continue
		}

		last := &merged[len(merged)-1]

		if !window.StartAt.After(last.EndAt) {
			if window.EndAt.After(last.EndAt) {
				last.EndAt = window.EndAt
			}
			continue
		}

		merged = append(merged, window)
	}

	return merged
}

func IntersectDuoAvailability(
	first, second []DuoAvailabilityWindow,
) []DuoAvailabilityWindow {
	first = normalizeDuoWindows(first)
	second = normalizeDuoWindows(second)

	result := []DuoAvailabilityWindow{}

	i, j := 0, 0

	for i < len(first) && j < len(second) {
		start := first[i].StartAt
		end := first[i].EndAt

		if second[j].StartAt.After(start) {
			start = second[j].StartAt
		}

		if second[j].EndAt.Before(end) {
			end = second[j].EndAt
		}

		if end.After(start) {
			result = append(result, DuoAvailabilityWindow{
				StartAt: start,
				EndAt:   end,
			})
		}

		if first[i].EndAt.Before(second[j].EndAt) {
			i++
		} else {
			j++
		}
	}

	return normalizeDuoWindows(result)
}

func duoWindowCovered(
	windows []DuoAvailabilityWindow,
	start, end time.Time,
) bool {
	if start.IsZero() || !end.After(start) {
		return false
	}

	for _, window := range normalizeDuoWindows(windows) {
		if !start.Before(window.StartAt) &&
			!end.After(window.EndAt) {
			return true
		}
	}

	return false
}

func EvaluateDuoAvailability(
	activePartners int,
	first, second []DuoAvailabilityWindow,
	start, end time.Time,
) DuoAvailabilityResult {
	result := DuoAvailabilityResult{
		PartnershipReady: duoPartnershipReady(activePartners),
		RequiredPartners: 2,
		SharedWindows:    []DuoAvailabilityWindow{},
	}

	if !result.PartnershipReady ||
		start.IsZero() ||
		!end.After(start) {
		return result
	}

	result.SharedWindows = IntersectDuoAvailability(
		first, second,
	)

	if duoWindowCovered(first, start, end) {
		result.AvailablePartners++
	}

	if duoWindowCovered(second, start, end) {
		result.AvailablePartners++
	}

	result.JointlyAvailable =
		result.AvailablePartners == 2 &&
			duoWindowCovered(result.SharedWindows, start, end)

	return result
}

func EvaluateDuoMatch(
	activePartners int,
	first, second []DuoAvailabilityWindow,
	start, end time.Time,
) DuoMatchResult {
	if start.IsZero() || !end.After(start) {
		return DuoMatchResult{
			Reason: "invalid_booking_period",
		}
	}

	availability := EvaluateDuoAvailability(
		activePartners, first, second, start, end,
	)

	if !availability.PartnershipReady {
		return DuoMatchResult{
			Reason: "partnership_incomplete",
		}
	}

	if !availability.JointlyAvailable {
		return DuoMatchResult{
			Reason: "joint_availability_required",
		}
	}

	return DuoMatchResult{
		Eligible:          true,
		AvailabilityScore: 100,
		Reason:            "jointly_available",
	}
}
