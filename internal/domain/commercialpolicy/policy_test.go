package commercialpolicy

import "testing"

func TestCommercialFamilyRoleMatrix(t *testing.T) {
	families := []struct {
		family Family
		role   string
	}{
		{Solo, "cleaner"},
		{Duo, "cleaner"},
		{SmallTeam, "cleaner"},
		{Company, "company"},
		{Recruiter, "recruiter"},
		{Household, "client"},
		{BusinessClient, "client"},
		{"unknown", ""},
		{"", ""},
	}

	roles := []string{
		"cleaner", "company", "recruiter",
		"client", "admin", "user", "",
	}

	for _, family := range families {
		for _, role := range roles {
			t.Run(string(family.family)+"/"+role, func(t *testing.T) {
				want := family.role != "" && family.role == role

				if got := ValidRoleFamily(role, family.family); got != want {
					t.Fatalf("got %v, want %v", got, want)
				}
			})
		}
	}
}

func TestCommercialFamilyTransitions(t *testing.T) {
	families := []Family{
		Solo, Duo, SmallTeam, Company,
		Recruiter, Household, BusinessClient,
		"unknown", "",
	}

	for _, from := range families {
		for _, to := range families {
			t.Run(string(from)+"_to_"+string(to), func(t *testing.T) {
				want := ValidFamily(from) && from == to

				got := SameFamilyChange(
					RoleType(from), from,
					RoleType(to), to,
				)

				if got != want {
					t.Fatalf("got %v, want %v", got, want)
				}
			})
		}
	}
}

func TestCommercialFamilyPermissions(t *testing.T) {
	cases := []struct {
		family             Family
		client             bool
		apply              bool
		recruit            bool
		businessProperties bool
	}{
		{Solo, false, true, false, false},
		{Duo, false, true, false, false},
		{SmallTeam, false, true, false, false},
		{Company, false, true, true, false},
		{Recruiter, false, false, true, false},
		{Household, true, false, false, false},
		{BusinessClient, true, false, false, true},
		{"unknown", false, false, false, false},
		{"", false, false, false, false},
	}

	for _, tc := range cases {
		t.Run(string(tc.family), func(t *testing.T) {
			if IsClientFamily(tc.family) != tc.client {
				t.Fatal("incorrect client family permission")
			}

			if CanApplyForCleaningJobs(tc.family) != tc.apply {
				t.Fatal("incorrect application permission")
			}

			if CanRecruit(tc.family) != tc.recruit {
				t.Fatal("incorrect recruitment permission")
			}

			if CanUseBusinessProperties(tc.family) != tc.businessProperties {
				t.Fatal("incorrect business property permission")
			}
		})
	}
}
