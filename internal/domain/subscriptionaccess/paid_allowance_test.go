package subscriptionaccess

import "testing"

func TestPaidAllowanceSecurity_Invalid(t *testing.T) {
	cases := []struct {
		name  string
		used  int
		limit int
	}{
		{"zero_limit", 0, 0},
		{"negative_limit", 0, -1},
		{"negative_usage", -1, 10},
		{"negative_usage_and_limit", -1, -1},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if paidAllowanceAvailable(tc.used, tc.limit) {
				t.Fatal("invalid paid allowance granted access")
			}
		})
	}
}

func TestPaidAllowanceSecurity_Finite(t *testing.T) {
	cases := []struct {
		name  string
		used  int
		limit int
		want  bool
	}{
		{"unused", 0, 10, true},
		{"below_limit", 5, 10, true},
		{"last_available", 9, 10, true},
		{"exact_limit", 10, 10, false},
		{"above_limit", 11, 10, false},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			status := &CleanerAccessStatus{
				Premium:              true,
				ApplicationCount:     tc.used,
				PaidApplicationLimit: tc.limit,
			}

			if got := cleanerApplicationAllowed(status); got != tc.want {
				t.Fatalf("got %v, want %v", got, tc.want)
			}
		})
	}
}

func TestPaidAllowanceSecurity_HighLimit(t *testing.T) {
	cases := []struct {
		name string
		used int
		want bool
	}{
		{"new_subscriber", 0, true},
		{"free_allowance_exhausted", 5, true},
		{"established_cleaner", 10000, true},
		{"last_available", 999998, true},
		{"configured_ceiling", 999999, false},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			status := &CleanerAccessStatus{
				Premium:               true,
				ApplicationCount:      tc.used,
				PaidApplicationLimit:  999999,
				FreeApplicationLimit:  5,
				ApplicationsToday:     100,
				DailyApplicationLimit: 5,
			}

			if got := cleanerApplicationAllowed(status); got != tc.want {
				t.Fatalf("got %v, want %v", got, tc.want)
			}
		})
	}
}

func TestPaidAllowanceSecurity_Posting(t *testing.T) {
	cases := []struct {
		name   string
		status *ClientAccessStatus
		want   bool
	}{
		{"missing_status", nil, false},
		{"not_premium", &ClientAccessStatus{
			PaidJobPostLimit: 10,
		}, false},
		{"zero_limit", &ClientAccessStatus{
			Premium: true,
		}, false},
		{"negative_limit", &ClientAccessStatus{
			Premium:          true,
			PaidJobPostLimit: -1,
		}, false},
		{"negative_usage", &ClientAccessStatus{
			Premium:          true,
			PaidJobPostLimit: 10,
			JobPostCount:     -1,
		}, false},
		{"negative_daily_usage", &ClientAccessStatus{
			Premium:          true,
			PaidJobPostLimit: 10,
			JobsPostedToday:  -1,
		}, false},
		{"below_limit", &ClientAccessStatus{
			Premium:          true,
			PaidJobPostLimit: 10,
			JobPostCount:     9,
		}, true},
		{"exact_limit", &ClientAccessStatus{
			Premium:          true,
			PaidJobPostLimit: 10,
			JobPostCount:     10,
		}, false},
		{"above_limit", &ClientAccessStatus{
			Premium:          true,
			PaidJobPostLimit: 10,
			JobPostCount:     11,
		}, false},
		{"included_posting", &ClientAccessStatus{
			Premium:           true,
			PaidJobPostLimit:  999999,
			JobPostCount:      100,
			JobsPostedToday:   20,
			DailyJobPostLimit: 5,
			FreeJobPostLimit:  5,
		}, true},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := paidPostingAllowed(tc.status); got != tc.want {
				t.Fatalf("got %v, want %v", got, tc.want)
			}
		})
	}
}
