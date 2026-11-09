package reputation

import "testing"

func TestCalculateReputationScore(t *testing.T) {
	tests := []struct {
		name     string
		input    *CleanerReputation
		expected int
	}{
		{
			name:     "nil reputation",
			input:    nil,
			expected: 0,
		},
		{
			name:     "new cleaner",
			input:    &CleanerReputation{},
			expected: 0,
		},
		{
			name: "verified new cleaner",
			input: &CleanerReputation{
				IsVerified: true,
			},
			expected: 10,
		},
		{
			name: "first completed job",
			input: &CleanerReputation{
				CompletedJobs: 1,
			},
			expected: 5,
		},
		{
			name: "two completed jobs",
			input: &CleanerReputation{
				CompletedJobs: 2,
			},
			expected: 10,
		},
		{
			name: "first five star review",
			input: &CleanerReputation{
				AverageRating: 5,
				TotalReviews:  1,
			},
			expected: 10,
		},
		{
			name: "first repeat client",
			input: &CleanerReputation{
				RepeatClients: 1,
			},
			expected: 8,
		},
		{
			name: "experienced unverified cleaner",
			input: &CleanerReputation{
				AverageRating:    5,
				TotalReviews:     3,
				CompletedJobs:    5,
				ReliabilityScore: 100,
				RepeatClients:    2,
			},
			expected: 90,
		},
		{
			name: "verified top performer",
			input: &CleanerReputation{
				AverageRating:    5,
				TotalReviews:     3,
				CompletedJobs:    5,
				ReliabilityScore: 100,
				RepeatClients:    2,
				IsVerified:       true,
			},
			expected: 100,
		},
		{
			name: "values capped at maximum",
			input: &CleanerReputation{
				AverageRating:    8,
				TotalReviews:     100,
				CompletedJobs:    500,
				ReliabilityScore: 150,
				RepeatClients:    100,
				IsVerified:       true,
			},
			expected: 100,
		},
		{
			name: "negative values do not earn points",
			input: &CleanerReputation{
				AverageRating:    -5,
				TotalReviews:     -3,
				CompletedJobs:    -10,
				ReliabilityScore: -20,
				RepeatClients:    -2,
			},
			expected: 0,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			actual := calculateReputationScore(tt.input)

			if actual != tt.expected {
				t.Fatalf(
					"expected reputation score %d, got %d",
					tt.expected,
					actual,
				)
			}
		})
	}
}
