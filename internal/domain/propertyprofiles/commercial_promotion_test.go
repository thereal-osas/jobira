package propertyprofiles

import (
	"errors"
	"testing"
)

func TestCommercialPromotionalPropertyCapacity(t *testing.T) {
	cases := []struct {
		name        string
		family      string
		tier        string
		paid        bool
		promotional bool
		limit       int
	}{
		{
			"household_standard_promotion",
			"household", "", false, true, 1,
		},
		{
			"business_standard_promotion",
			"business_client", "", false, true, 5,
		},
		{
			"paid_premium_precedence",
			"business_client", "premium", true, true, 10,
		},
		{
			"expired_business_promotion",
			"business_client", "standard", false, false, 1,
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			capacity, err := resolveEffectivePropertyCapacity(
				tc.family,
				tc.tier,
				tc.paid,
				tc.promotional,
			)

			if err != nil {
				t.Fatal(err)
			}

			if !capacity.Restricted ||
				capacity.Limit != tc.limit {
				t.Fatalf("incorrect capacity: %+v", capacity)
			}

			if err := enforceCommercialPropertyCapacity(
				capacity,
				tc.limit-1,
			); err != nil {
				t.Fatalf("available capacity denied: %v", err)
			}

			if err := enforceCommercialPropertyCapacity(
				capacity,
				tc.limit,
			); !errors.Is(err, ErrPropertyLimitReached) {
				t.Fatalf("exhausted capacity accepted: %v", err)
			}
		})
	}

	t.Run("invalid_promotional_family", func(t *testing.T) {
		for _, family := range []string{
			"solo",
			"duo",
			"small_team",
			"recruiter",
			"unknown",
		} {
			_, err := resolveEffectivePropertyCapacity(
				family,
				"standard",
				false,
				true,
			)

			if !errors.Is(err, ErrForbidden) {
				t.Fatalf("invalid family accepted: %s", family)
			}
		}
	})
}
