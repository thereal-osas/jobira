package jobs

import (
	"encoding/json"
	"testing"
)

func TestJobPurposeJSONContract(t *testing.T) {
	purposes := []string{
		"personal_cleaning",
		"rental_cleaning",
		"airbnb_cleaning",
		"commercial_cleaning",
		"recruitment",
	}

	for _, purpose := range purposes {
		t.Run(purpose, func(t *testing.T) {
			raw := []byte(`{"job_purpose":"` + purpose + `"}`)

			var create CreateJobRequest
			if err := json.Unmarshal(raw, &create); err != nil {
				t.Fatal(err)
			}
			if create.JobPurpose != purpose {
				t.Fatal("create purpose not preserved")
			}

			var update UpdateJobRequest
			if err := json.Unmarshal(raw, &update); err != nil {
				t.Fatal(err)
			}
			if update.JobPurpose == nil ||
				*update.JobPurpose != purpose {
				t.Fatal("update purpose not preserved")
			}

			job := Job{JobPurpose: purpose}
			encoded, err := json.Marshal(job)
			if err != nil {
				t.Fatal(err)
			}

			var decoded Job
			if err := json.Unmarshal(encoded, &decoded); err != nil {
				t.Fatal(err)
			}
			if decoded.JobPurpose != purpose {
				t.Fatal("model purpose not preserved")
			}
		})
	}
}

func TestJobPurposeLegacyJSONCompatibility(t *testing.T) {
	var create CreateJobRequest
	if err := json.Unmarshal([]byte(`{}`), &create); err != nil {
		t.Fatal(err)
	}
	if create.JobPurpose != "" {
		t.Fatal("unexpected default purpose")
	}

	var update UpdateJobRequest
	if err := json.Unmarshal([]byte(`{}`), &update); err != nil {
		t.Fatal(err)
	}
	if update.JobPurpose != nil {
		t.Fatal("omitted purpose must remain nil")
	}

	if err := json.Unmarshal(
		[]byte(`{"job_purpose":""}`), &update,
	); err != nil {
		t.Fatal(err)
	}

	if update.JobPurpose == nil || *update.JobPurpose != "" {
		t.Fatal("explicit empty purpose must be distinguishable")
	}
}
