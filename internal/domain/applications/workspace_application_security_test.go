package applications

import "testing"

func TestWorkspaceApplicationOwnershipPolicy(t *testing.T) {
	cases := []struct {
		name   string
		role   string
		family string
		status string
		owner  bool
		want   bool
	}{
		{"SoloCleaner", "cleaner", "solo", "active", false, true},
		{"DuoOwner", "cleaner", "duo", "active", true, true},
		{"SmallTeamOwner", "cleaner", "small_team", "active", true, true},
		{"CompanyOwner", "company", "company", "active", true, true},
		{"DuoNonOwner", "cleaner", "duo", "active", false, false},
		{"SmallTeamNonOwner", "cleaner", "small_team", "active", false, false},
		{"CompanyNonOwner", "company", "company", "active", false, false},
		{"InvalidCompanyRole", "cleaner", "company", "active", true, false},
		{"SuspendedOwner", "company", "company", "suspended", true, false},
		{"RecruiterDenied", "recruiter", "recruiter", "active", true, false},
		{"HouseholdDenied", "client", "household", "active", false, false},
		{"BusinessClientDenied", "client", "business_client", "active", false, false},
		{"PlatformAdminDenied", "admin", "", "active", true, false},
		{"MissingFamilyDenied", "cleaner", "", "active", false, false},
		{"IndependentHiredCleaner", "cleaner", "solo", "active", false, true},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got := applicationAccountAllowed(
				tc.role,
				tc.family,
				tc.status,
				tc.owner,
			)

			if got != tc.want {
				t.Fatalf("allowed=%v, expected=%v", got, tc.want)
			}
		})
	}
}
