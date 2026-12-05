package jobs

import (
	"context"
	"errors"
	"testing"
)

func TestPublishingMutationPurposeMatrix(t *testing.T) {
	purposes := []string{
		"personal_cleaning",
		"rental_cleaning",
		"airbnb_cleaning",
		"commercial_cleaning",
		"recruitment",
	}

	type proposal struct {
		name  string
		value *string
	}

	requested := []proposal{
		{name: "omitted", value: nil},
	}

	empty := ""
	requested = append(requested, proposal{
		name:  "explicit_empty",
		value: &empty,
	})

	for _, purpose := range purposes {
		value := purpose
		requested = append(requested, proposal{
			name:  purpose,
			value: &value,
		})
	}

	for _, existing := range purposes {
		for _, proposed := range requested {
			t.Run(existing+"/"+proposed.name, func(t *testing.T) {
				repo := &purposeAuthorizationRepository{
					family: "company",
				}

				service := &Service{repo: repo}

				job := &Job{
					JobPurpose:  existing,
					ListingType: "shift",
					JobType:     "domestic",
				}

				switch existing {
				case "recruitment":
					job.ListingType = "job"
				case "airbnb_cleaning":
					job.JobType = "airbnb"
				case "commercial_cleaning":
					job.JobType = "commercial"
				}

				err := service.authorizeJobMutationPurpose(
					context.Background(),
					1,
					job,
					proposed.value,
					job.ListingType,
					job.JobType,
					nil,
				)

				allowed := proposed.value == nil ||
					*proposed.value == existing

				if allowed && err != nil {
					t.Fatalf("expected success, got %v", err)
				}

				if !allowed && !errors.Is(err, ErrForbidden) {
					t.Fatalf("expected forbidden, got %v", err)
				}

				if !allowed && repo.calls != 0 {
					t.Fatal("unauthorized mutation reached identity lookup")
				}

				if allowed && repo.calls != 1 {
					t.Fatal("authorized mutation missed identity lookup")
				}

				if job.JobPurpose != existing {
					t.Fatal("existing purpose was modified")
				}
			})
		}
	}
}

func TestPublishingMutationClassificationRejections(t *testing.T) {
	cases := []struct {
		name     string
		family   string
		purpose  string
		listing  string
		category string
		want     error
	}{
		{"household_commercial", "household", "personal_cleaning", "shift", "commercial", ErrForbidden},
		{"household_airbnb", "household", "personal_cleaning", "shift", "airbnb", ErrForbidden},
		{"household_recruitment", "household", "personal_cleaning", "job", "domestic", ErrForbidden},
		{"business_recruitment", "business_client", "recruitment", "job", "domestic", ErrForbidden},
		{"recruiter_cleaning", "recruiter", "personal_cleaning", "shift", "domestic", ErrForbidden},
		{"solo_reopen", "solo", "personal_cleaning", "shift", "domestic", ErrForbidden},
		{"duo_reopen", "duo", "personal_cleaning", "shift", "domestic", ErrForbidden},
		{"team_reopen", "small_team", "personal_cleaning", "shift", "domestic", ErrForbidden},
		{"unknown_family", "unknown", "personal_cleaning", "shift", "domestic", ErrForbidden},
		{"legacy_unclassified", "household", "", "shift", "domestic", ErrInvalidInput},
		{"invalid_listing", "company", "personal_cleaning", "unknown", "domestic", ErrForbidden},
		{"invalid_category", "company", "personal_cleaning", "shift", "unknown", ErrForbidden},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			repo := &purposeAuthorizationRepository{
				family: tc.family,
			}

			service := &Service{repo: repo}
			job := &Job{JobPurpose: tc.purpose}

			err := service.authorizeJobMutationPurpose(
				context.Background(),
				1,
				job,
				nil,
				tc.listing,
				tc.category,
				nil,
			)

			if !errors.Is(err, tc.want) {
				t.Fatalf("expected %v, got %v", tc.want, err)
			}
		})
	}
}

func TestPublishingMutationFailureProtection(t *testing.T) {
	job := &Job{JobPurpose: "personal_cleaning"}

	t.Run("database_failure", func(t *testing.T) {
		expected := errors.New("database unavailable")
		repo := &purposeAuthorizationRepository{err: expected}
		service := &Service{repo: repo}

		err := service.authorizeJobMutationPurpose(
			context.Background(), 1, job, nil,
			"shift", "domestic", nil,
		)

		if !errors.Is(err, expected) {
			t.Fatalf("expected database error, got %v", err)
		}
	})

	t.Run("cancelled_context", func(t *testing.T) {
		ctx, cancel := context.WithCancel(context.Background())
		cancel()

		repo := &purposeAuthorizationRepository{}
		service := &Service{repo: repo}

		err := service.authorizeJobMutationPurpose(
			ctx, 1, job, nil,
			"shift", "domestic", nil,
		)

		if !errors.Is(err, context.Canceled) || repo.calls != 0 {
			t.Fatalf("unexpected result: %v", err)
		}
	})

	t.Run("nil_job", func(t *testing.T) {
		service := &Service{}

		err := service.authorizeJobMutationPurpose(
			context.Background(), 1, nil, nil,
			"shift", "domestic", nil,
		)

		if !errors.Is(err, ErrInvalidInput) {
			t.Fatalf("expected invalid input, got %v", err)
		}
	})

	t.Run("zero_requester", func(t *testing.T) {
		service := &Service{}

		err := service.authorizeJobMutationPurpose(
			context.Background(), 0, job, nil,
			"shift", "domestic", nil,
		)

		if !errors.Is(err, ErrInvalidInput) {
			t.Fatalf("expected invalid input, got %v", err)
		}
	})
}
