package jobs

import (
	"testing"
)

func TestSameJobRequest(t *testing.T) {
	companyID := uint(7)
	sourceID := uint(12)

	job := &Job{
		CompanyID:         &companyID,
		Title:             "Office cleaner",
		Description:       "Weekly office cleaning",
		Location:          "London",
		JobType:           "commercial",
		ListingType:       "shift",
		Budget:            100,
		RepostedFromJobID: &sourceID,
	}

	req := CreateJobRequest{
		CompanyID:         &companyID,
		Title:             "Office cleaner",
		Description:       "Weekly office cleaning",
		Location:          "London",
		JobType:           "commercial",
		ListingType:       "shift",
		Budget:            100,
		RepostedFromJobID: &sourceID,
	}

	if !sameJobRequest(job, req) {
		t.Fatal("expected identical job request to match")
	}

	req.Budget = 150

	if sameJobRequest(job, req) {
		t.Fatal("expected changed budget to cause conflict")
	}

	req.Budget = 100
	req.RepostedFromJobID = nil

	if sameJobRequest(job, req) {
		t.Fatal("expected changed repost source to cause conflict")
	}
}

func TestSameJobRequestNilJob(t *testing.T) {
	if sameJobRequest(nil, CreateJobRequest{}) {
		t.Fatal("nil job must never match")
	}
}

func TestSameOptionalUint(t *testing.T) {
	a := uint(5)
	b := uint(5)
	c := uint(6)

	tests := []struct {
		name string
		a    *uint
		b    *uint
		want bool
	}{
		{"both nil", nil, nil, true},
		{"first nil", nil, &a, false},
		{"second nil", &a, nil, false},
		{"same value", &a, &b, true},
		{"different values", &a, &c, false},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := sameOptionalUint(tt.a, tt.b)
			if got != tt.want {
				t.Fatalf("expected %v, got %v", tt.want, got)
			}
		})
	}
}
