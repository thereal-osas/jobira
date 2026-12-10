package reputation

import "testing"

func TestLifetimeCredentialCategories(t *testing.T) {
	for _, tc := range []struct {
		credential string
		expected   uint
	}{
		{"id", 1},
		{"right_to_work", 2},
		{"dbs", 3},
		{"utr", 4},
		{"public_liability_insurance", 5},
		{" DBs ", 3},
		{"unsupported", 0},
	} {
		t.Run(tc.credential, func(t *testing.T) {
			if got := LifetimeCredentialSource(tc.credential); got != tc.expected {
				t.Fatalf("source=%d expected=%d", got, tc.expected)
			}
		})
	}
}

func TestLifetimeReliabilityEligibility(t *testing.T) {
	for _, tc := range []struct {
		name      string
		completed int
		score     int
		expected  bool
	}{
		{"insufficient_bookings", 9, 100, false},
		{"insufficient_reliability", 10, 89, false},
		{"exact_threshold", 10, 90, true},
		{"experienced_reliable", 100, 95, true},
		{"no_completed_bookings", 0, 100, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			input := &CleanerReputation{
				CompletedJobs:    tc.completed,
				ReliabilityScore: tc.score,
			}

			if got := LifetimeReliabilityEligible(input); got != tc.expected {
				t.Fatalf("eligible=%v expected=%v", got, tc.expected)
			}
		})
	}

	if LifetimeReliabilityEligible(nil) {
		t.Fatal("nil reputation must not qualify")
	}
}
