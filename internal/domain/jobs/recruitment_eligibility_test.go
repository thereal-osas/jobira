package jobs

import "testing"

func TestIsRecruitmentListing(t *testing.T) {
	tests := []struct {
		name        string
		listingType string
		want        bool
	}{
		{"job vacancy", "job", true},
		{"uppercase job", "JOB", true},
		{"job with spaces", "  job  ", true},
		{"cleaning shift", "shift", false},
		{"contract opportunity", "contract", false},
		{"empty listing", "", false},
		{"unknown listing", "other", false},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := IsRecruitmentListing(tt.listingType)

			if got != tt.want {
				t.Fatalf(
					"IsRecruitmentListing(%q) = %v, want %v",
					tt.listingType,
					got,
					tt.want,
				)
			}
		})
	}
}
