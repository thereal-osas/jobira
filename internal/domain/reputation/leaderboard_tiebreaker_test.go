package reputation

import "testing"

func TestLeaderboardTieBreakers(t *testing.T) {
	base := LeaderboardEntry{
		CleanerID:        10,
		ReliabilityScore: 90,
		AverageRating:    4.5,
		TotalReviews:     20,
		CompletedJobs:    30,
	}

	tests := []struct {
		name     string
		modify   func(*LeaderboardEntry)
		expected int
	}{
		{
			name: "higher reliability wins",
			modify: func(e *LeaderboardEntry) {
				e.ReliabilityScore = 95
			},
			expected: -1,
		},
		{
			name: "lower reliability loses",
			modify: func(e *LeaderboardEntry) {
				e.ReliabilityScore = 85
			},
			expected: 1,
		},
		{
			name: "higher rating wins",
			modify: func(e *LeaderboardEntry) {
				e.AverageRating = 4.9
			},
			expected: -1,
		},
		{
			name: "lower rating loses",
			modify: func(e *LeaderboardEntry) {
				e.AverageRating = 4.0
			},
			expected: 1,
		},
		{
			name: "more reviews wins",
			modify: func(e *LeaderboardEntry) {
				e.TotalReviews = 25
			},
			expected: -1,
		},
		{
			name: "fewer reviews loses",
			modify: func(e *LeaderboardEntry) {
				e.TotalReviews = 15
			},
			expected: 1,
		},
		{
			name: "more completed jobs wins",
			modify: func(e *LeaderboardEntry) {
				e.CompletedJobs = 35
			},
			expected: -1,
		},
		{
			name: "fewer completed jobs loses",
			modify: func(e *LeaderboardEntry) {
				e.CompletedJobs = 25
			},
			expected: 1,
		},
		{
			name: "lower cleaner ID wins final tie",
			modify: func(e *LeaderboardEntry) {
				e.CleanerID = 5
			},
			expected: -1,
		},
		{
			name: "higher cleaner ID loses final tie",
			modify: func(e *LeaderboardEntry) {
				e.CleanerID = 20
			},
			expected: 1,
		},
		{
			name:     "identical entries remain tied",
			modify:   func(e *LeaderboardEntry) {},
			expected: 0,
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			right := base
			tc.modify(&right)

			actual := compareLeaderboardTieBreakers(base, right)

			if actual != tc.expected {
				t.Fatalf(
					"expected comparison %d, got %d",
					tc.expected,
					actual,
				)
			}
		})
	}
}

func TestLeaderboardTieBreakersSymmetry(t *testing.T) {
	a := LeaderboardEntry{
		CleanerID:        10,
		ReliabilityScore: 90,
		AverageRating:    4.8,
	}

	b := LeaderboardEntry{
		CleanerID:        20,
		ReliabilityScore: 90,
		AverageRating:    4.5,
	}

	forward := compareLeaderboardTieBreakers(a, b)
	reverse := compareLeaderboardTieBreakers(b, a)

	if forward != -reverse {
		t.Fatalf(
			"comparison is not symmetric: forward=%d reverse=%d",
			forward,
			reverse,
		)
	}

	if forward != 1 {
		t.Fatalf("expected higher rating to win, got %d", forward)
	}
}
