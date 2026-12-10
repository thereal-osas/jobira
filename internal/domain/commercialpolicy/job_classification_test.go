package commercialpolicy

import "testing"

func TestJobClassificationAllowed(t *testing.T) {
	cases := []struct {
		name     string
		family   string
		purpose  JobPurpose
		listing  string
		job      string
		property string
	}{
		{"household_domestic", "household", PurposePersonalCleaning, "shift", "domestic", "house"},
		{"household_flat", "household", PurposePersonalCleaning, "shift", "domestic", "flat"},
		{"household_deep", "household", PurposePersonalCleaning, "shift", "deep_clean", "house"},
		{"household_eot", "household", PurposePersonalCleaning, "shift", "end_of_tenancy", "flat"},
		{"household_no_property", "household", PurposePersonalCleaning, "shift", "domestic", ""},
		{"business_rental", "business_client", PurposeRentalCleaning, "shift", "domestic", "house"},
		{"business_airbnb", "business_client", PurposeAirbnbCleaning, "shift", "airbnb", "airbnb"},
		{"business_office", "business_client", PurposeCommercialCleaning, "shift", "commercial", "office"},
		{"business_commercial", "business_client", PurposeCommercialCleaning, "shift", "commercial", "commercial"},
		{"business_eot", "business_client", PurposeRentalCleaning, "shift", "end_of_tenancy", "flat"},
		{"company_recruitment", "company", PurposeRecruitment, "job", "domestic", ""},
		{"agency_recruitment", "recruiter", PurposeRecruitment, "job", "commercial", ""},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if !ValidateJobClassification(
				tc.family, tc.purpose, tc.listing,
				tc.job, tc.property,
			) {
				t.Fatal("valid classification rejected")
			}
		})
	}
}

func TestJobClassificationRejected(t *testing.T) {
	cases := []struct {
		name     string
		family   string
		purpose  JobPurpose
		listing  string
		job      string
		property string
	}{
		{"household_rental", "household", PurposeRentalCleaning, "shift", "domestic", "house"},
		{"household_airbnb", "household", PurposeAirbnbCleaning, "shift", "airbnb", "airbnb"},
		{"household_commercial", "household", PurposeCommercialCleaning, "shift", "commercial", "office"},
		{"household_recruitment", "household", PurposeRecruitment, "job", "domestic", ""},
		{"business_recruitment", "business_client", PurposeRecruitment, "job", "domestic", ""},
		{"agency_cleaning", "recruiter", PurposePersonalCleaning, "shift", "domestic", "house"},
		{"solo_posting", "solo", PurposePersonalCleaning, "shift", "domestic", "house"},
		{"duo_posting", "duo", PurposePersonalCleaning, "shift", "domestic", "house"},
		{"team_posting", "small_team", PurposePersonalCleaning, "shift", "domestic", "house"},
		{"airbnb_disguised_domestic", "household", PurposePersonalCleaning, "shift", "airbnb", "house"},
		{"commercial_disguised_domestic", "household", PurposePersonalCleaning, "shift", "commercial", "house"},
		{"airbnb_property_bypass", "household", PurposePersonalCleaning, "shift", "domestic", "airbnb"},
		{"office_property_bypass", "household", PurposePersonalCleaning, "shift", "domestic", "office"},
		{"commercial_property_bypass", "household", PurposePersonalCleaning, "shift", "domestic", "commercial"},
		{"other_property_bypass", "household", PurposePersonalCleaning, "shift", "domestic", "other"},
		{"recruitment_listing_bypass", "household", PurposePersonalCleaning, "job", "domestic", "house"},
		{"recruitment_shift_bypass", "recruiter", PurposeRecruitment, "shift", "domestic", ""},
		{"recruitment_property", "company", PurposeRecruitment, "job", "domestic", "house"},
		{"unknown_family", "", PurposePersonalCleaning, "shift", "domestic", "house"},
		{"unknown_purpose", "household", "", "shift", "domestic", "house"},
		{"unknown_listing", "household", PurposePersonalCleaning, "invalid", "domestic", "house"},
		{"unknown_job", "household", PurposePersonalCleaning, "shift", "invalid", "house"},
		{"unknown_property", "household", PurposePersonalCleaning, "shift", "domestic", "invalid"},
		{"business_airbnb_mismatch", "business_client", PurposeRentalCleaning, "shift", "airbnb", "flat"},
		{"business_commercial_mismatch", "business_client", PurposeRentalCleaning, "shift", "commercial", "house"},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if ValidateJobClassification(
				tc.family, tc.purpose, tc.listing,
				tc.job, tc.property,
			) {
				t.Fatal("forbidden classification accepted")
			}
		})
	}
}
