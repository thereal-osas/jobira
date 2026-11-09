package jobs

import "testing"

func TestHashJobRequest(t *testing.T) {
	req := CreateJobRequest{
		Title:       "Domestic cleaner",
		Description: "Weekly cleaning",
		Location:    "London",
		JobType:     "domestic",
		ListingType: "shift",
		Budget:      75,
	}

	first, err := hashJobRequest(req)
	if err != nil {
		t.Fatal(err)
	}

	second, err := hashJobRequest(req)
	if err != nil {
		t.Fatal(err)
	}

	if first != second {
		t.Fatal("identical requests must produce the same hash")
	}

	if len(first) != 64 {
		t.Fatalf("expected 64-character SHA-256 hash, got %d", len(first))
	}

	req.Budget = 100

	changed, err := hashJobRequest(req)
	if err != nil {
		t.Fatal(err)
	}

	if changed == first {
		t.Fatal("different job requests must produce different hashes")
	}
}
