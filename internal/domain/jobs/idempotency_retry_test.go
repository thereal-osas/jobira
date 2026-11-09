package jobs

import (
	"testing"
)

func TestIdempotencyFingerprintSurvivesJobEdit(t *testing.T) {
	req := CreateJobRequest{
		Title:       "Office cleaning",
		Description: "Weekly cleaning",
		Location:    "London",
		JobType:     "commercial",
		ListingType: "shift",
		Budget:      100,
	}

	originalHash, err := hashJobRequest(req)
	if err != nil {
		t.Fatal(err)
	}

	job := &Job{
		Title:                  req.Title,
		Description:            req.Description,
		Location:               req.Location,
		JobType:                req.JobType,
		ListingType:            req.ListingType,
		Budget:                 req.Budget,
		IdempotencyRequestHash: &originalHash,
	}

	// Simulate an edit after the original job was created.
	job.Title = "Updated office cleaning"
	job.Budget = 150

	retryHash, err := hashJobRequest(req)
	if err != nil {
		t.Fatal(err)
	}

	if *job.IdempotencyRequestHash != retryHash {
		t.Fatal("original fingerprint must remain valid after job edits")
	}

	if sameJobRequest(job, req) {
		t.Fatal("expected mutable job fields to differ after editing")
	}
}

func TestDifferentDuplicateSourcesProduceDifferentHashes(t *testing.T) {
	firstSource := uint(10)
	secondSource := uint(20)

	req := CreateJobRequest{
		Title:             "Domestic cleaning",
		Description:       "Weekly cleaning",
		Location:          "London",
		JobType:           "domestic",
		ListingType:       "shift",
		Budget:            75,
		RepostedFromJobID: &firstSource,
	}

	firstHash, err := hashJobRequest(req)
	if err != nil {
		t.Fatal(err)
	}

	req.RepostedFromJobID = &secondSource

	secondHash, err := hashJobRequest(req)
	if err != nil {
		t.Fatal(err)
	}

	if firstHash == secondHash {
		t.Fatal("different repost sources must produce different fingerprints")
	}
}
