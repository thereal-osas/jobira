package companyaccounts

import "testing"

func TestCommercialWorkspaceSeatConsumption(t *testing.T) {
	cases := []struct {
		name     string
		family   string
		role     string
		status   string
		expected bool
	}{
		{"CompanyOwnerFree", "company", "owner", "active", false},
		{"CompanyCleaner", "company", "cleaner", "active", true},
		{"CompanyAdministrator", "company", "admin", "active", true},
		{"InactiveCleaner", "company", "cleaner", "inactive", false},
		{"InactiveAdministrator", "company", "admin", "inactive", false},
		{"DuoOwnerPreserved", "duo", "owner", "active", true},
		{"DuoCleanerPreserved", "duo", "cleaner", "active", true},
		{"SmallTeamCleanerPreserved", "small_team", "cleaner", "active", true},
		{"SmallTeamAdminPreserved", "small_team", "admin", "active", false},
		{"ExternalRecruitment", "recruiter", "cleaner", "active", false},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			actual := commercialMemberConsumesSeat(
				tc.family, tc.role, tc.status,
			)

			if actual != tc.expected {
				t.Fatalf("expected=%v actual=%v", tc.expected, actual)
			}
		})
	}
}

func TestCommercialWorkspaceSeatTransitions(t *testing.T) {
	cases := []struct {
		name      string
		family    string
		oldRole   string
		oldStatus string
		newRole   string
		newStatus string
		expected  bool
	}{
		{"ReactivateCleaner", "company", "cleaner", "inactive", "cleaner", "active", true},
		{"ReactivateAdministrator", "company", "admin", "inactive", "admin", "active", true},
		{"PromoteCleaner", "company", "cleaner", "active", "admin", "active", false},
		{"DemoteAdministrator", "company", "admin", "active", "cleaner", "active", false},
		{"DeactivateCleaner", "company", "cleaner", "active", "cleaner", "inactive", false},
		{"DeactivateAdministrator", "company", "admin", "active", "admin", "inactive", false},
		{"RepeatedActivation", "company", "admin", "active", "admin", "active", false},
		{"InactiveRoleChange", "company", "cleaner", "inactive", "admin", "inactive", false},
		{"SmallTeamDemotion", "small_team", "admin", "active", "cleaner", "active", true},
		{"SmallTeamPromotion", "small_team", "cleaner", "active", "admin", "active", false},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			actual := commercialMemberNeedsSeat(
				tc.family,
				tc.oldRole,
				tc.oldStatus,
				tc.newRole,
				tc.newStatus,
			)

			if actual != tc.expected {
				t.Fatalf("expected=%v actual=%v", tc.expected, actual)
			}
		})
	}
}

func TestCommercialWorkspaceSeatRemaining(t *testing.T) {
	cases := []struct {
		name     string
		limit    int
		used     int
		expected int
	}{
		{"FourIncluded", 4, 0, 4},
		{"ThreeOccupied", 4, 3, 1},
		{"FullWorkspace", 4, 4, 0},
		{"AdditionalPaidSeats", 7, 4, 3},
		{"OverCapacity", 4, 7, 0},
		{"NoEntitlement", 0, 0, 0},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			actual := commercialSeatRemaining(tc.limit, tc.used)

			if actual != tc.expected {
				t.Fatalf("expected=%d actual=%d", tc.expected, actual)
			}
		})
	}
}
