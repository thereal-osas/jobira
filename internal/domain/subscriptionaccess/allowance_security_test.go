package subscriptionaccess

import "testing"

type allowanceSecurityCase struct {
	name       string
	total      int
	freeLimit  int
	daily      int
	dailyLimit int
	premium    bool
	trial      bool
	expected   bool
}

func runAllowanceSecurityCases(
	t *testing.T,
	cases []allowanceSecurityCase,
) {
	t.Helper()

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			paidLimit := 0
			if tc.premium {
				paidLimit = 999999
			}
			status := &CleanerAccessStatus{
				ApplicationCount:      tc.total,
				FreeApplicationsUsed:  tc.total,
				FreeApplicationLimit:  tc.freeLimit,
				ApplicationsToday:     tc.daily,
				DailyApplicationLimit: tc.dailyLimit,
				Premium:               tc.premium,
				PaidApplicationLimit:  paidLimit,
				TrialActive:           tc.trial,
			}

			actual := cleanerApplicationAllowed(status)

			if actual != tc.expected {
				t.Fatalf(
					"expected allowed=%v, got %v",
					tc.expected,
					actual,
				)
			}
		})
	}
}

func TestAllowanceSecurityLifetime(t *testing.T) {
	runAllowanceSecurityCases(t, []allowanceSecurityCase{
		{"first_application", 0, 5, 0, 5, false, false, true},
		{"final_free_application", 4, 5, 0, 5, false, false, true},
		{"exact_lifetime_limit", 5, 5, 0, 5, false, false, false},
		{"above_lifetime_limit", 6, 5, 0, 5, false, false, false},
		{"zero_free_allowance", 0, 0, 0, 5, false, false, false},
		{"configurable_allowance", 9, 10, 0, 5, false, false, true},
	})
}

func TestAllowanceSecurityDaily(t *testing.T) {
	runAllowanceSecurityCases(t, []allowanceSecurityCase{
		{"below_daily_limit", 4, 10, 4, 5, false, false, true},
		{"exact_daily_limit", 5, 10, 5, 5, false, false, true},
		{"above_daily_limit", 6, 10, 6, 5, false, false, true},
		{"new_day_available", 4, 5, 0, 5, false, false, true},
		{"new_day_lifetime_exhausted", 5, 5, 0, 5, false, false, false},
		{"zero_daily_allowance", 0, 5, 0, 0, false, false, true},
	})
}

func TestAllowanceSecurityTrial(t *testing.T) {
	runAllowanceSecurityCases(t, []allowanceSecurityCase{
		{"active_trial", 0, 5, 0, 5, false, true, true},
		{"trial_lifetime_exceeded", 10, 5, 1, 5, false, true, true},
		{"trial_daily_boundary", 10, 5, 5, 5, false, true, true},
		{"trial_daily_exceeded", 10, 5, 6, 5, false, true, true},
		{"expired_trial", 10, 5, 0, 5, false, false, false},
		{"expired_trial_remaining_free", 2, 5, 0, 5, false, false, true},
	})
}

func TestAllowanceSecurityPaidAndInvalid(t *testing.T) {
	runAllowanceSecurityCases(t, []allowanceSecurityCase{
		{"paid_lifetime_exceeded", 100, 5, 0, 5, true, false, true},
		{"paid_daily_exceeded", 100, 5, 20, 5, true, false, true},
		{"paid_access_removed", 100, 5, 0, 5, false, false, false},
		{"negative_total", -1, 5, 0, 5, false, false, false},
		{"negative_daily", 0, 5, -1, 5, false, false, false},
		{"negative_free_limit", 0, -1, 0, 5, false, false, false},
	})
}
