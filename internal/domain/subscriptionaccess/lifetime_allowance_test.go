package subscriptionaccess

import "testing"

func TestCommercialLifetimeAllowance(t *testing.T) {
	cases := []struct {
		name      string
		used      int
		limit     int
		allowed   bool
		remaining int
	}{
		{"new_cleaner", 0, 5, true, 5},
		{"cleaner_four_used", 4, 5, true, 1},
		{"cleaner_exhausted", 5, 5, false, 0},
		{"cleaner_over_limit", 6, 5, false, 0},
		{"new_client", 0, 2, true, 2},
		{"client_one_used", 1, 2, true, 1},
		{"client_exhausted", 2, 2, false, 0},
		{"negative_usage", -1, 5, false, 0},
		{"zero_limit", 0, 0, false, 0},
		{"negative_limit", 0, -1, false, 0},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := LifetimeAllowanceAvailable(
				tc.used, tc.limit,
			); got != tc.allowed {
				t.Fatalf("allowed: want %v, got %v",
					tc.allowed, got)
			}

			if got := RemainingLifetimeAllowance(
				tc.used, tc.limit,
			); got != tc.remaining {
				t.Fatalf("remaining: want %d, got %d",
					tc.remaining, got)
			}
		})
	}
}

func TestCommercialLifetimeConsumption(t *testing.T) {
	cases := []struct {
		name    string
		paid    bool
		trial   bool
		launch  bool
		payg    bool
		consume bool
	}{
		{"free_application", false, false, false, false, true},
		{"free_post", false, false, false, false, true},
		{"paid_application", true, false, false, false, false},
		{"paid_post", true, false, false, false, false},
		{"trial_application", false, true, false, false, false},
		{"trial_post", false, true, false, false, false},
		{"launch_application", false, false, true, false, false},
		{"launch_post", false, false, true, false, false},
		{"payg_post", false, false, false, true, false},
		{"paid_during_launch", true, false, true, false, false},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got := ConsumesLifetimeAllowance(
				tc.paid,
				tc.trial,
				tc.launch,
				tc.payg,
			)

			if got != tc.consume {
				t.Fatalf("consume: want %v, got %v",
					tc.consume, got)
			}
		})
	}
}
