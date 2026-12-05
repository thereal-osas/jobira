package reputation

import "testing"

func TestLifetimeRewardPolicy(t *testing.T) {
	expected := map[XPEvent]int{
		XPCompletedBooking:       5,
		XPPositiveVerifiedReview: 3,
		XPRepeatBooking:          3,
		XPPaidReferral:           2,
		XPVerifiedCredential:     5,
		XPReliabilityMilestone:   10,
		XPBookings50:             25,
		XPBookings100:            50,
		XPBookings500:            100,
		XPBookings1000:           250,
	}

	for event, want := range expected {
		t.Run(string(event), func(t *testing.T) {
			got, ok := RewardForEvent(event)

			if !ok || got != want {
				t.Fatalf(
					"reward=%d expected=%d valid=%v",
					got, want, ok,
				)
			}
		})
	}
}

func TestLifetimeMilestoneThresholds(t *testing.T) {
	for completed, want := range map[int64]int{
		0:     0,
		49:    0,
		50:    1,
		99:    1,
		100:   2,
		499:   2,
		500:   3,
		999:   3,
		1000:  4,
		10000: 4,
	} {
		got := CompletedBookingMilestones(completed)

		if len(got) != want {
			t.Fatalf(
				"completed=%d milestones=%v expected=%d",
				completed, got, want,
			)
		}
	}
}

func TestLifetimeXPRemainsUncapped(t *testing.T) {
	for _, total := range []int{
		100, 400, 1000, 10000, 1000000,
	} {
		stage := CalculateXPStage(total)

		if stage.TotalXP != total {
			t.Fatalf(
				"XP capped: got=%d expected=%d",
				stage.TotalXP, total,
			)
		}
	}
}

func TestLifetimeReputationRemainsBounded(t *testing.T) {
	reputation := &CleanerReputation{
		AverageRating:    5,
		TotalReviews:     10000,
		CompletedJobs:    10000,
		RepeatClients:    10000,
		ReliabilityScore: 100,
		IsVerified:       true,
	}

	if got := calculateReputationScore(reputation); got != 100 {
		t.Fatalf("reputation=%d expected=100", got)
	}
}
