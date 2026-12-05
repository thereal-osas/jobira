package subscriptionaccess

import (
	"testing"
	"time"
)

func TestCommercialAccountLaunchAllowance(t *testing.T) {
	start := time.Date(
		2027, time.March, 1,
		0, 0, 0, 0, time.UTC,
	)

	active := start.AddDate(0, 1, 0)

	cases := []struct {
		name      string
		role      string
		family    string
		status    string
		enabled   bool
		available bool
		paid      bool
		posting   bool
		now       time.Time
		expected  bool
	}{
		{"solo_application", "cleaner", "solo", "active", true, true, false, false, active, true},
		{"duo_application", "cleaner", "duo", "active", true, true, false, false, active, true},
		{"small_team_application", "cleaner", "small_team", "active", true, true, false, false, active, true},
		{"company_application", "company", "company", "active", true, true, false, false, active, true},
		{"company_posting", "company", "company", "active", true, true, false, true, active, true},
		{"recruiter_posting", "recruiter", "recruiter", "active", true, true, false, true, active, true},
		{"household_posting", "client", "household", "active", true, true, false, true, active, true},
		{"business_posting", "client", "business_client", "active", true, true, false, true, active, true},
		{"solo_posting_rejected", "cleaner", "solo", "active", true, true, false, true, active, false},
		{"household_application_rejected", "client", "household", "active", true, true, false, false, active, false},
		{"recruiter_application_rejected", "recruiter", "recruiter", "active", true, true, false, false, active, false},
		{"cross_role_rejected", "client", "solo", "active", true, true, false, false, active, false},
		{"inactive_account_rejected", "cleaner", "solo", "inactive", true, true, false, false, active, false},
		{"suspended_account_rejected", "company", "company", "suspended", true, true, false, true, active, false},
		{"disabled_standard_rejected", "cleaner", "solo", "active", true, false, false, false, active, false},
		{"paid_subscription_precedence", "company", "company", "active", true, true, true, true, active, false},
		{"disabled_launch_rejected", "cleaner", "solo", "active", false, true, false, false, active, false},
		{"before_launch_rejected", "client", "household", "active", true, true, false, true, start.Add(-time.Nanosecond), false},
		{"last_promotional_instant", "cleaner", "solo", "active", true, true, false, false, start.AddDate(0, 2, 0).Add(-time.Nanosecond), true},
		{"exact_promotional_expiry", "client", "business_client", "active", true, true, false, true, start.AddDate(0, 2, 0), false},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got := commercialLaunchAllowanceAllowed(
				tc.role,
				tc.family,
				tc.status,
				tc.enabled,
				start,
				tc.now,
				tc.available,
				tc.paid,
				tc.posting,
			)

			if got != tc.expected {
				t.Fatalf(
					"expected %v, got %v",
					tc.expected,
					got,
				)
			}

			consumes := ConsumesLifetimeAllowance(
				tc.paid,
				false,
				got,
				false,
			)

			if consumes != (!tc.paid && !tc.expected) {
				t.Fatal("incorrect lifetime allowance policy")
			}
		})
	}
}
