package subscriptionaccess

import "testing"

func TestCommercialApplicationAccess(t *testing.T) {
	cases := []struct {
		name      string
		total     int
		freeUsed  int
		today     int
		paid      bool
		trial     bool
		paidLimit int
		want      bool
	}{
		{"new_cleaner", 0, 0, 0, false, false, 0, true},
		{"four_free_used", 4, 4, 4, false, false, 0, true},
		{"five_free_used", 5, 5, 5, false, false, 0, false},
		{"paid_history_preserves_free", 100, 0, 0, false, false, 0, true},
		{"paid_history_four_free", 104, 4, 0, false, false, 0, true},
		{"paid_history_exhausted_free", 105, 5, 0, false, false, 0, false},
		{"active_subscription", 100, 5, 100, true, false, 1000, true},
		{"paid_limit_exhausted", 1000, 0, 0, true, false, 1000, false},
		{"trial_preserves_free", 100, 5, 100, false, true, 0, true},
		{"invalid_free_counter", 0, -1, 0, false, false, 0, false},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			status := &CleanerAccessStatus{
				ApplicationCount:      tc.total,
				FreeApplicationsUsed:  tc.freeUsed,
				FreeApplicationLimit:  5,
				ApplicationsToday:     tc.today,
				DailyApplicationLimit: 5,
				Premium:               tc.paid,
				TrialActive:           tc.trial,
				PaidApplicationLimit:  tc.paidLimit,
			}

			status.CanApply = cleanerApplicationAllowed(status)

			if status.CanApply != tc.want {
				t.Fatalf("want %v, got %v",
					tc.want, status.CanApply)
			}

			err := classifyApplicationAllowance(status)

			if (err == nil) != tc.want {
				t.Fatalf("classification mismatch: %v", err)
			}
		})
	}
}
