package jobs

import "testing"

func TestJobPurposeFingerprintSecurity(t *testing.T) {
	purposes := []string{
		"",
		"personal_cleaning",
		"rental_cleaning",
		"airbnb_cleaning",
		"commercial_cleaning",
		"recruitment",
	}

	seen := make(map[string]string)

	for _, purpose := range purposes {
		t.Run(purpose+"_fingerprint", func(t *testing.T) {
			req := CreateJobRequest{
				Title:       "Purpose fingerprint",
				Description: "Regression test",
				Location:    "London",
				JobType:     "domestic",
				ListingType: "shift",
				JobPurpose:  purpose,
				Budget:      100,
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
				t.Fatal("fingerprint is not deterministic")
			}

			if previous, exists := seen[first]; exists {
				t.Fatalf(
					"purpose collision: %q and %q",
					previous, purpose,
				)
			}

			seen[first] = purpose
		})
	}
}

func TestJobPurposeIdempotencyMatrix(t *testing.T) {
	purposes := []string{
		"",
		"personal_cleaning",
		"rental_cleaning",
		"airbnb_cleaning",
		"commercial_cleaning",
		"recruitment",
	}

	for _, existing := range purposes {
		for _, requested := range purposes {
			t.Run(existing+"_to_"+requested, func(t *testing.T) {
				job := &Job{
					Title:       "Cleaning",
					Description: "Test",
					Location:    "London",
					JobType:     "domestic",
					ListingType: "shift",
					JobPurpose:  existing,
					Budget:      100,
				}

				req := CreateJobRequest{
					Title:       job.Title,
					Description: job.Description,
					Location:    job.Location,
					JobType:     job.JobType,
					ListingType: job.ListingType,
					JobPurpose:  requested,
					Budget:      job.Budget,
				}

				want := existing == requested

				if got := sameJobRequest(job, req); got != want {
					t.Fatalf(
						"existing=%q requested=%q got=%v want=%v",
						existing, requested, got, want,
					)
				}
			})
		}
	}
}
