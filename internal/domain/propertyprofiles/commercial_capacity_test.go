package propertyprofiles

import (
	"errors"
	"testing"
)

func TestCommercialPropertyCapacity(t *testing.T) {
	cases := []struct {
		name       string
		family     string
		tier       string
		paid       bool
		limit      int
		restricted bool
		denied     bool
	}{
		{
			name:       "household_free",
			family:     "household",
			limit:      1,
			restricted: true,
		},
		{
			name:       "household_standard",
			family:     "household",
			tier:       "standard",
			paid:       true,
			limit:      1,
			restricted: true,
		},
		{
			name:       "household_premium",
			family:     "household",
			tier:       "premium",
			paid:       true,
			limit:      2,
			restricted: true,
		},
		{
			name:       "business_standard",
			family:     "business_client",
			tier:       "standard",
			paid:       true,
			limit:      5,
			restricted: true,
		},
		{
			name:       "business_premium",
			family:     "business_client",
			tier:       "premium",
			paid:       true,
			limit:      10,
			restricted: true,
		},
		{
			name:       "expired_household_premium",
			family:     "household",
			tier:       "premium",
			limit:      1,
			restricted: true,
		},
		{
			name:       "business_free",
			family:     "business_client",
			limit:      1,
			restricted: true,
		},
		{
			name:   "company_policy_preserved",
			family: "company",
			tier:   "premium",
			paid:   true,
		},
		{
			name:   "unauthorized_cleaner_family",
			family: "solo",
			denied: true,
		},
		{
			name:   "unknown_paid_tier",
			family: "household",
			tier:   "enterprise",
			paid:   true,
			denied: true,
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			capacity, err := resolveCommercialPropertyCapacity(
				tc.family,
				tc.tier,
				tc.paid,
			)

			if tc.denied {
				if !errors.Is(err, ErrForbidden) {
					t.Fatalf("expected forbidden, got %v", err)
				}

				return
			}

			if err != nil {
				t.Fatal(err)
			}

			if capacity.Limit != tc.limit ||
				capacity.Restricted != tc.restricted {
				t.Fatalf("unexpected capacity: %+v", capacity)
			}

			if !capacity.Restricted {
				if err := enforceCommercialPropertyCapacity(
					capacity, 100,
				); err != nil {
					t.Fatal(err)
				}

				return
			}

			if err := enforceCommercialPropertyCapacity(
				capacity, tc.limit-1,
			); err != nil {
				t.Fatalf("available capacity rejected: %v", err)
			}

			if err := enforceCommercialPropertyCapacity(
				capacity, tc.limit,
			); !errors.Is(err, ErrPropertyLimitReached) {
				t.Fatalf("full capacity not rejected: %v", err)
			}

			if err := enforceCommercialPropertyCapacity(
				capacity, tc.limit+1,
			); !errors.Is(err, ErrPropertyLimitReached) {
				t.Fatalf("excess capacity not rejected: %v", err)
			}

			if err := enforceCommercialPropertyCapacity(
				capacity, -1,
			); !errors.Is(err, ErrInvalidInput) {
				t.Fatalf("invalid count not rejected: %v", err)
			}
		})
	}
}
