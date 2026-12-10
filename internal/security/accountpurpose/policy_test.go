package accountpurpose

import "testing"

func TestAccountFamilyValidity(t *testing.T) {
	families := []string{
		Solo, Duo, SmallTeam, Company,
		Recruiter, Household, BusinessClient,
	}

	for _, family := range families {
		t.Run(family, func(t *testing.T) {
			if !ValidFamily(family) {
				t.Fatal("valid family rejected")
			}
		})
	}

	for _, family := range []string{
		"", "admin", "user", "premium",
		"standard", "unknown", "HOUSEHOLD",
	} {
		t.Run("invalid_"+family, func(t *testing.T) {
			if ValidFamily(family) {
				t.Fatal("invalid family accepted")
			}
		})
	}
}

func TestAccountFamilyPurchaseIsolation(t *testing.T) {
	families := []string{
		Solo, Duo, SmallTeam, Company,
		Recruiter, Household, BusinessClient,
		"", "admin",
	}

	for _, family := range families {
		for _, plan := range families {
			t.Run(family+"_to_"+plan, func(t *testing.T) {
				expected := ValidFamily(family) &&
					family == plan

				if CanPurchasePlan(family, plan) != expected {
					t.Fatal("incorrect purchase authorisation")
				}
			})
		}
	}
}

func TestAccountFamilyCapabilities(t *testing.T) {
	cases := []struct {
		family  string
		apply   bool
		clean   bool
		recruit bool
	}{
		{Solo, true, false, false},
		{Duo, true, false, false},
		{SmallTeam, true, false, false},
		{Company, true, false, true},
		{Recruiter, false, false, true},
		{Household, false, true, false},
		{BusinessClient, false, true, false},
		{"", false, false, false},
		{"admin", false, false, false},
	}

	for _, tc := range cases {
		t.Run(tc.family, func(t *testing.T) {
			if CanApply(tc.family) != tc.apply {
				t.Fatal("incorrect application permission")
			}
			if CanPostCleaning(tc.family) != tc.clean {
				t.Fatal("incorrect cleaning permission")
			}
			if CanRecruit(tc.family) != tc.recruit {
				t.Fatal("incorrect recruitment permission")
			}
		})
	}
}

func TestAccountFamilyPropertyIsolation(t *testing.T) {
	families := []string{
		Solo, Duo, SmallTeam, Company,
		Recruiter, Household, BusinessClient,
		"", "admin",
	}

	types := []string{
		"house", "flat", "airbnb",
		"office", "commercial", "other",
		"", "unknown",
	}

	for _, family := range families {
		for _, propertyType := range types {
			t.Run(family+"_"+propertyType, func(t *testing.T) {
				expected := false

				if family == Household {
					expected = propertyType == "house" ||
						propertyType == "flat"
				}

				if family == BusinessClient {
					expected = propertyType != "" &&
						propertyType != "unknown"
				}

				if CanUsePropertyType(family, propertyType) != expected {
					t.Fatal("incorrect property permission")
				}
			})
		}
	}
}
