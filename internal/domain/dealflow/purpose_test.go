package dealflow

import "testing"

func TestDealFlowPurposePolicy(t *testing.T) {
	cases := []struct {
		purpose string
		allowed bool
	}{
		{"personal_cleaning", true},
		{"rental_cleaning", true},
		{"airbnb_cleaning", true},
		{"commercial_cleaning", true},
		{"recruitment", false},
		{"", false},
		{"cleaning_service", false},
		{"unknown", false},
	}

	for _, tc := range cases {
		t.Run(tc.purpose, func(t *testing.T) {
			if got := isCleaningPurpose(tc.purpose); got != tc.allowed {
				t.Fatalf(
					"purpose %q: expected %v, got %v",
					tc.purpose, tc.allowed, got,
				)
			}
		})
	}
}
