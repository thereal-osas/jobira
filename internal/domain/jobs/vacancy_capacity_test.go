package jobs

import "testing"

func TestRemainingVacancyCount(t *testing.T) {
	cases := []struct {
		name     string
		capacity int
		filled   int
		want     int
	}{
		{"default_single_vacancy", 0, 0, 1},
		{"ordinary_unfilled", 1, 0, 1},
		{"ordinary_filled", 1, 1, 0},
		{"recruitment_unfilled", 10, 0, 10},
		{"recruitment_partially_filled", 10, 4, 6},
		{"recruitment_fully_filled", 10, 10, 0},
		{"historical_overcapacity", 10, 12, 0},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got := remainingVacancyCount(tc.capacity, tc.filled)
			if got != tc.want {
				t.Fatalf("expected %d, got %d", tc.want, got)
			}
		})
	}
}
