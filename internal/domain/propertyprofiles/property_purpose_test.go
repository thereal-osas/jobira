package propertyprofiles

import "testing"

func TestPropertyPurposeTypeMatrix(t *testing.T) {
	purposes := []string{
		"personal_cleaning",
		"rental_cleaning",
		"airbnb_cleaning",
		"commercial_cleaning",
		"recruitment",
		"",
		"unknown",
	}

	types := []string{
		"house",
		"flat",
		"airbnb",
		"office",
		"commercial",
		"other",
		"",
		"unknown",
	}

	for _, purpose := range purposes {
		for _, propertyType := range types {
			t.Run(purpose+"/"+propertyType, func(t *testing.T) {
				validPurpose :=
					purpose == "personal_cleaning" ||
						purpose == "rental_cleaning" ||
						purpose == "airbnb_cleaning" ||
						purpose == "commercial_cleaning"

				allowed := false

				if validPurpose {
					switch propertyType {
					case "house", "flat":
						allowed = true
					case "airbnb":
						allowed = purpose == "airbnb_cleaning"
					case "office", "commercial":
						allowed = purpose == "commercial_cleaning"
					case "other":
						allowed = purpose != "personal_cleaning"
					}
				}

				if got := ValidPropertyPurpose(
					purpose, propertyType,
				); got != allowed {
					t.Fatalf(
						"purpose=%q type=%q got=%v want=%v",
						purpose, propertyType, got, allowed,
					)
				}
			})
		}
	}
}

func TestPropertyPurposeFamilyMatrix(t *testing.T) {
	families := []string{
		"solo",
		"duo",
		"small_team",
		"company",
		"recruiter",
		"household",
		"business_client",
		"",
		"unknown",
	}

	purposes := []string{
		"personal_cleaning",
		"rental_cleaning",
		"airbnb_cleaning",
		"commercial_cleaning",
		"recruitment",
		"",
	}

	for _, family := range families {
		for _, purpose := range purposes {
			t.Run(family+"/"+purpose, func(t *testing.T) {
				cleaning :=
					purpose == "personal_cleaning" ||
						purpose == "rental_cleaning" ||
						purpose == "airbnb_cleaning" ||
						purpose == "commercial_cleaning"

				allowed := cleaning &&
					(family == "company" ||
						family == "business_client" ||
						(family == "household" &&
							purpose == "personal_cleaning"))

				if got := CanManagePropertyPurpose(
					family, purpose, "house",
				); got != allowed {
					t.Fatalf(
						"family=%q purpose=%q got=%v want=%v",
						family, purpose, got, allowed,
					)
				}
			})
		}
	}
}

func TestPropertyPurposeRequestValidation(t *testing.T) {
	cases := []struct {
		name         string
		purpose      string
		propertyType string
		want         bool
	}{
		{"personal_house", "personal_cleaning", "house", true},
		{"rental_flat", "rental_cleaning", "flat", true},
		{"airbnb_property", "airbnb_cleaning", "airbnb", true},
		{"commercial_office", "commercial_cleaning", "office", true},
		{"personal_office", "personal_cleaning", "office", false},
		{"rental_airbnb", "rental_cleaning", "airbnb", false},
		{"recruitment_property", "recruitment", "house", false},
		{"unknown_purpose", "unknown", "house", false},
		{"legacy_omission", "", "house", true},
		{"normalized_purpose", " PERSONAL_CLEANING ", " HOUSE ", true},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			req := CreatePropertyRequest{
				Name:            "Test property",
				PropertyType:    tc.propertyType,
				PropertyPurpose: tc.purpose,
				AddressLine1:    "Test address",
				City:            "London",
				Postcode:        "E1 1AA",
			}

			req.Normalize()

			if got := req.Validate(); got != tc.want {
				t.Fatalf("got=%v want=%v", got, tc.want)
			}
		})
	}
}
