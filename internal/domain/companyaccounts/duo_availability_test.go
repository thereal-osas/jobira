package companyaccounts

import (
	"testing"
	"time"
)

func TestDuoAvailabilityAcceptance(t *testing.T) {
	base := time.Date(
		2027, 1, 10, 0, 0, 0, 0, time.UTC,
	)

	at := func(hour int) time.Time {
		return base.Add(time.Duration(hour) * time.Hour)
	}

	window := func(start, end int) DuoAvailabilityWindow {
		return DuoAvailabilityWindow{
			StartAt: at(start),
			EndAt:   at(end),
		}
	}

	t.Run("01_shared_availability", func(t *testing.T) {
		result := IntersectDuoAvailability(
			[]DuoAvailabilityWindow{window(8, 14)},
			[]DuoAvailabilityWindow{window(10, 16)},
		)

		if len(result) != 1 ||
			!result[0].StartAt.Equal(at(10)) ||
			!result[0].EndAt.Equal(at(14)) {
			t.Fatalf("Incorrect intersection: %+v", result)
		}
	})

	t.Run("02_non_overlapping_schedules", func(t *testing.T) {
		result := IntersectDuoAvailability(
			[]DuoAvailabilityWindow{window(8, 10)},
			[]DuoAvailabilityWindow{window(10, 12)},
		)

		if len(result) != 0 {
			t.Fatal("Adjacent schedules must not overlap")
		}
	})

	t.Run("03_incomplete_partnership", func(t *testing.T) {
		for _, count := range []int{0, 1, 3} {
			result := EvaluateDuoAvailability(
				count,
				[]DuoAvailabilityWindow{window(8, 16)},
				[]DuoAvailabilityWindow{window(8, 16)},
				at(10), at(12),
			)

			if result.PartnershipReady ||
				result.JointlyAvailable {
				t.Fatalf("Invalid partner count: %d", count)
			}
		}
	})

	t.Run("04_both_partners_available", func(t *testing.T) {
		result := EvaluateDuoAvailability(
			2,
			[]DuoAvailabilityWindow{window(8, 16)},
			[]DuoAvailabilityWindow{window(9, 14)},
			at(10), at(12),
		)

		if !result.JointlyAvailable ||
			result.AvailablePartners != 2 ||
			result.RequiredPartners != 2 {
			t.Fatalf("Incorrect availability: %+v", result)
		}
	})

	t.Run("05_only_one_partner_available", func(t *testing.T) {
		result := EvaluateDuoAvailability(
			2,
			[]DuoAvailabilityWindow{window(8, 16)},
			[]DuoAvailabilityWindow{window(12, 16)},
			at(10), at(12),
		)

		if result.JointlyAvailable ||
			result.AvailablePartners != 1 {
			t.Fatalf("Incorrect availability: %+v", result)
		}
	})

	t.Run("06_schedule_gaps", func(t *testing.T) {
		result := EvaluateDuoAvailability(
			2,
			[]DuoAvailabilityWindow{
				window(8, 10),
				window(11, 14),
			},
			[]DuoAvailabilityWindow{window(8, 14)},
			at(9), at(12),
		)

		if result.JointlyAvailable {
			t.Fatal("Booking must not cross availability gap")
		}
	})

	t.Run("07_merge_contiguous_windows", func(t *testing.T) {
		result := EvaluateDuoAvailability(
			2,
			[]DuoAvailabilityWindow{
				window(11, 14),
				window(8, 11),
				window(9, 12),
			},
			[]DuoAvailabilityWindow{window(8, 14)},
			at(9), at(13),
		)

		if !result.JointlyAvailable ||
			len(result.SharedWindows) != 1 {
			t.Fatalf("Incorrect merged availability: %+v", result)
		}
	})

	t.Run("08_timezone_equivalence", func(t *testing.T) {
		zone := time.FixedZone("UTC+2", 7200)

		result := EvaluateDuoAvailability(
			2,
			[]DuoAvailabilityWindow{window(8, 14)},
			[]DuoAvailabilityWindow{
				{
					StartAt: at(8).In(zone),
					EndAt:   at(14).In(zone),
				},
			},
			at(10), at(12),
		)

		if !result.JointlyAvailable {
			t.Fatal("Equivalent UTC periods must match")
		}
	})

	t.Run("09_invalid_periods", func(t *testing.T) {
		result := IntersectDuoAvailability(
			[]DuoAvailabilityWindow{
				window(12, 10),
				window(10, 10),
				{},
			},
			[]DuoAvailabilityWindow{window(8, 16)},
		)

		if len(result) != 0 {
			t.Fatal("Invalid windows must be excluded")
		}

		match := EvaluateDuoMatch(
			2, nil, nil, at(12), at(10),
		)

		if match.Eligible ||
			match.Reason != "invalid_booking_period" {
			t.Fatalf("Invalid period accepted: %+v", match)
		}
	})

	t.Run("10_matching_eligibility", func(t *testing.T) {
		windows := []DuoAvailabilityWindow{window(8, 16)}

		accepted := EvaluateDuoMatch(
			2, windows, windows, at(10), at(12),
		)

		unavailable := EvaluateDuoMatch(
			2, windows, nil, at(10), at(12),
		)

		incomplete := EvaluateDuoMatch(
			1, windows, windows, at(10), at(12),
		)

		if !accepted.Eligible ||
			accepted.AvailabilityScore != 100 ||
			unavailable.Eligible ||
			unavailable.AvailabilityScore != 0 ||
			unavailable.Reason != "joint_availability_required" ||
			incomplete.Eligible ||
			incomplete.Reason != "partnership_incomplete" {
			t.Fatal("Incorrect matching eligibility")
		}
	})
}
