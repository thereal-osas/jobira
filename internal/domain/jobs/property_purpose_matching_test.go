package jobs

import (
	"errors"
	"testing"
)

func TestPropertyPurposeMatchingMatrix(t *testing.T) {
	purposes := []string{
		"personal_cleaning",
		"rental_cleaning",
		"airbnb_cleaning",
		"commercial_cleaning",
		"recruitment",
		"",
		"unknown",
	}

	for i, jobPurpose := range purposes {
		for _, propertyPurpose := range purposes {
			t.Run(
				jobPurpose+"/"+propertyPurpose,
				func(t *testing.T) {
					allowed := i < 4 &&
						jobPurpose == propertyPurpose

					err := authorizePropertyPurposeMatch(
						jobPurpose,
						propertyPurpose,
					)

					if allowed && err != nil {
						t.Fatalf(
							"expected allowed: %v", err,
						)
					}

					if !allowed &&
						!errors.Is(err, ErrForbidden) {
						t.Fatalf(
							"expected forbidden: %v", err,
						)
					}
				},
			)
		}
	}
}

func TestPropertyPurposeMatchingMalformedValues(t *testing.T) {
	cases := []struct {
		name     string
		job      string
		property string
	}{
		{
			"uppercase_job",
			"PERSONAL_CLEANING",
			"personal_cleaning",
		},
		{
			"uppercase_property",
			"personal_cleaning",
			"PERSONAL_CLEANING",
		},
		{
			"leading_space",
			" personal_cleaning",
			"personal_cleaning",
		},
		{
			"trailing_space",
			"personal_cleaning",
			"personal_cleaning ",
		},
		{
			"both_unknown",
			"unknown",
			"unknown",
		},
		{
			"both_empty",
			"",
			"",
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			err := authorizePropertyPurposeMatch(
				tc.job, tc.property,
			)

			if !errors.Is(err, ErrForbidden) {
				t.Fatalf("expected forbidden: %v", err)
			}
		})
	}
}
