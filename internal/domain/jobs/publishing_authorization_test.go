package jobs

import (
	"context"
	"errors"
	"testing"
)

type purposeAuthorizationRepository struct {
	Repository
	family string
	err    error
	calls  int
}

func (r *purposeAuthorizationRepository) ResolvePublishingFamily(
	ctx context.Context,
	userID uint,
	companyID *uint,
) (string, error) {
	r.calls++
	return r.family, r.err
}

func TestPublishingAuthorizationServiceMatrix(t *testing.T) {
	families := []string{
		"solo",
		"duo",
		"small_team",
		"company",
		"recruiter",
		"household",
		"business_client",
	}

	purposes := []string{
		"personal_cleaning",
		"rental_cleaning",
		"airbnb_cleaning",
		"commercial_cleaning",
		"recruitment",
	}

	for _, family := range families {
		for _, purpose := range purposes {
			t.Run(family+"/"+purpose, func(t *testing.T) {
				repo := &purposeAuthorizationRepository{
					family: family,
				}

				service := &Service{repo: repo}

				req := CreateJobRequest{
					JobPurpose:  purpose,
					ListingType: "shift",
					JobType:     "domestic",
				}

				switch purpose {
				case "recruitment":
					req.ListingType = "job"
				case "airbnb_cleaning":
					req.JobType = "airbnb"
				case "commercial_cleaning":
					req.JobType = "commercial"
				}

				allowed :=
					family == "company" ||
						(family == "household" &&
							purpose == "personal_cleaning") ||
						(family == "business_client" &&
							purpose != "recruitment") ||
						(family == "recruiter" &&
							purpose == "recruitment")

				err := service.authorizeNewJobPurpose(
					context.Background(),
					1,
					req,
				)

				if allowed && err != nil {
					t.Fatalf("expected authorization, got %v", err)
				}

				if !allowed && !errors.Is(err, ErrForbidden) {
					t.Fatalf("expected forbidden, got %v", err)
				}

				if repo.calls != 1 {
					t.Fatalf("expected one identity lookup, got %d", repo.calls)
				}
			})
		}
	}
}

func TestPublishingAuthorizationServiceRejections(t *testing.T) {
	cases := []struct {
		name     string
		family   string
		purpose  string
		listing  string
		category string
		want     error
	}{
		{"missing_purpose", "household", "", "shift", "domestic", ErrInvalidInput},
		{"unknown_purpose", "company", "unknown", "shift", "domestic", ErrForbidden},
		{"unknown_family", "unknown", "personal_cleaning", "shift", "domestic", ErrForbidden},
		{"household_commercial", "household", "personal_cleaning", "shift", "commercial", ErrForbidden},
		{"household_airbnb", "household", "personal_cleaning", "shift", "airbnb", ErrForbidden},
		{"cleaning_as_recruitment", "company", "personal_cleaning", "job", "domestic", ErrForbidden},
		{"recruitment_as_shift", "recruiter", "recruitment", "shift", "domestic", ErrForbidden},
		{"invalid_category", "company", "personal_cleaning", "shift", "unknown", ErrForbidden},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			repo := &purposeAuthorizationRepository{
				family: tc.family,
			}

			service := &Service{repo: repo}

			err := service.authorizeNewJobPurpose(
				context.Background(),
				1,
				CreateJobRequest{
					JobPurpose:  tc.purpose,
					ListingType: tc.listing,
					JobType:     tc.category,
				},
			)

			if !errors.Is(err, tc.want) {
				t.Fatalf("expected %v, got %v", tc.want, err)
			}
		})
	}
}

func TestPublishingAuthorizationServiceFailures(t *testing.T) {
	req := CreateJobRequest{
		JobPurpose:  "personal_cleaning",
		ListingType: "shift",
		JobType:     "domestic",
	}

	t.Run("database_failure", func(t *testing.T) {
		expected := errors.New("identity database unavailable")

		repo := &purposeAuthorizationRepository{
			err: expected,
		}

		service := &Service{repo: repo}

		err := service.authorizeNewJobPurpose(
			context.Background(), 1, req,
		)

		if !errors.Is(err, expected) {
			t.Fatalf("expected database failure, got %v", err)
		}
	})

	t.Run("missing_identity", func(t *testing.T) {
		repo := &purposeAuthorizationRepository{
			err: ErrForbidden,
		}

		service := &Service{repo: repo}

		err := service.authorizeNewJobPurpose(
			context.Background(), 1, req,
		)

		if !errors.Is(err, ErrForbidden) {
			t.Fatalf("expected forbidden, got %v", err)
		}
	})

	t.Run("cancelled_context", func(t *testing.T) {
		ctx, cancel := context.WithCancel(context.Background())
		cancel()

		repo := &purposeAuthorizationRepository{}
		service := &Service{repo: repo}

		err := service.authorizeNewJobPurpose(ctx, 1, req)

		if !errors.Is(err, context.Canceled) || repo.calls != 0 {
			t.Fatalf("unexpected cancellation result: %v", err)
		}
	})

	t.Run("zero_requester", func(t *testing.T) {
		repo := &purposeAuthorizationRepository{}
		service := &Service{repo: repo}

		err := service.authorizeNewJobPurpose(
			context.Background(), 0, req,
		)

		if !errors.Is(err, ErrInvalidInput) || repo.calls != 0 {
			t.Fatalf("unexpected requester validation: %v", err)
		}
	})

	t.Run("resolver_unavailable", func(t *testing.T) {
		service := &Service{}

		err := service.authorizeNewJobPurpose(
			context.Background(), 1, req,
		)

		if !errors.Is(err, ErrForbidden) {
			t.Fatalf("expected forbidden, got %v", err)
		}
	})
}
