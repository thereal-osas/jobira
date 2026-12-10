package commercialpolicy

import "testing"

func TestJobPurposeFamilyMatrix(t *testing.T) {
	purposes := []JobPurpose{
		PurposePersonalCleaning,
		PurposeRentalCleaning,
		PurposeAirbnbCleaning,
		PurposeCommercialCleaning,
		PurposeRecruitment,
	}

	cases := []struct {
		family  string
		allowed []bool
	}{
		{"solo", []bool{false, false, false, false, false}},
		{"duo", []bool{false, false, false, false, false}},
		{"small_team", []bool{false, false, false, false, false}},
		{"company", []bool{true, true, true, true, true}},
		{"recruiter", []bool{false, false, false, false, true}},
		{"household", []bool{true, false, false, false, false}},
		{"business_client", []bool{true, true, true, true, false}},
	}

	for _, tc := range cases {
		for i, purpose := range purposes {
			t.Run(tc.family+"/"+string(purpose), func(t *testing.T) {
				got := CanPublishJobPurpose(tc.family, purpose)
				if got != tc.allowed[i] {
					t.Fatalf(
						"expected %v, got %v",
						tc.allowed[i], got,
					)
				}
			})
		}
	}
}

func TestJobPurposeUnknownFamily(t *testing.T) {
	families := []string{
		"",
		"user",
		"admin",
		"client",
		"cleaner",
		"invalid",
		"HOUSEHOLD",
		" household ",
	}

	purposes := []JobPurpose{
		PurposePersonalCleaning,
		PurposeRentalCleaning,
		PurposeAirbnbCleaning,
		PurposeCommercialCleaning,
		PurposeRecruitment,
	}

	for _, family := range families {
		for _, purpose := range purposes {
			t.Run(family+"/"+string(purpose), func(t *testing.T) {
				if CanPublishJobPurpose(family, purpose) {
					t.Fatal("unknown family received permission")
				}
			})
		}
	}
}

func TestJobPurposeUnknownPurpose(t *testing.T) {
	families := []string{
		"solo",
		"duo",
		"small_team",
		"company",
		"recruiter",
		"household",
		"business_client",
	}

	purposes := []JobPurpose{
		"",
		"invalid",
		"RECRUITMENT",
		" recruitment ",
	}

	for _, family := range families {
		for _, purpose := range purposes {
			t.Run(family+"/"+string(purpose), func(t *testing.T) {
				if CanPublishJobPurpose(family, purpose) {
					t.Fatal("unknown purpose received permission")
				}
			})
		}
	}
}
