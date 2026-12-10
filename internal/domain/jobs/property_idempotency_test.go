package jobs

import "testing"

func TestPropertyIDChangesJobRequestHash(t *testing.T) {
	req := CreateJobRequest{
		Title:       "Domestic cleaner",
		Description: "Weekly cleaning",
		Location:    "London",
		JobType:     "domestic",
		ListingType: "shift",
		Budget:      75,
	}

	original, err := hashJobRequest(req)
	if err != nil {
		t.Fatal(err)
	}

	propertyID := uint(10)
	req.PropertyID = &propertyID

	withProperty, err := hashJobRequest(req)
	if err != nil {
		t.Fatal(err)
	}

	if original == withProperty {
		t.Fatal("adding a property must change the request hash")
	}

	otherPropertyID := uint(11)
	req.PropertyID = &otherPropertyID

	changed, err := hashJobRequest(req)
	if err != nil {
		t.Fatal(err)
	}

	if changed == withProperty {
		t.Fatal("changing property must change the request hash")
	}

	req.PropertyID = nil

	restored, err := hashJobRequest(req)
	if err != nil {
		t.Fatal(err)
	}

	if restored != original {
		t.Fatal("removing property must restore original hash")
	}
}

func TestSameJobRequestChecksPropertyID(t *testing.T) {
	propertyID := uint(10)

	job := &Job{
		PropertyID:  &propertyID,
		Title:       "Domestic cleaner",
		Description: "Weekly cleaning",
		Location:    "London",
		JobType:     "domestic",
		ListingType: "shift",
		Budget:      75,
	}

	req := CreateJobRequest{
		PropertyID:  &propertyID,
		Title:       job.Title,
		Description: job.Description,
		Location:    job.Location,
		JobType:     job.JobType,
		ListingType: job.ListingType,
		Budget:      job.Budget,
	}

	if !sameJobRequest(job, req) {
		t.Fatal("matching property must be accepted")
	}

	otherPropertyID := uint(11)
	req.PropertyID = &otherPropertyID

	if sameJobRequest(job, req) {
		t.Fatal("different property must cause conflict")
	}

	req.PropertyID = nil

	if sameJobRequest(job, req) {
		t.Fatal("removed property must cause conflict")
	}
}
