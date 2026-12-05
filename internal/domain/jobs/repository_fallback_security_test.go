package jobs

import (
    "context"
    "errors"
    "testing"
)

type missingPublishingResolverRepository struct {
    Repository
}

func TestMissingPublishingResolverSecurity(t *testing.T) {
    service := &Service{
        repo: &missingPublishingResolverRepository{},
    }

    purposes := []string{
        "",
        "personal_cleaning",
        "rental_cleaning",
        "airbnb_cleaning",
        "commercial_cleaning",
        "recruitment",
        "unknown",
    }

    for _, purpose := range purposes {
        t.Run("purpose_"+purpose, func(t *testing.T) {
            req := CreateJobRequest{
                JobPurpose: purpose,
                JobType: "domestic",
                ListingType: "shift",
            }

            err := service.authorizeNewJobPurpose(
                context.Background(), 7, req,
            )

            if !errors.Is(err, ErrForbidden) {
                t.Fatalf("expected forbidden, got %v", err)
            }
        })
    }
}

func TestIdempotentRetryMissingResolverSecurity(t *testing.T) {
    service := &Service{
        repo: &missingPublishingResolverRepository{},
    }

    purposes := []string{
        "",
        "personal_cleaning",
        "rental_cleaning",
        "airbnb_cleaning",
        "commercial_cleaning",
        "recruitment",
        "unknown",
    }

    for _, purpose := range purposes {
        t.Run("retry_"+purpose, func(t *testing.T) {
            req := CreateJobRequest{
                JobPurpose: purpose,
                JobType: "domestic",
                ListingType: "shift",
            }

            err := service.authorizeIdempotentRetry(
                context.Background(), 7, req,
            )

            if !errors.Is(err, ErrForbidden) {
                t.Fatalf("expected forbidden, got %v", err)
            }
        })
    }
}

func TestIdempotentRetryEmptyPurposeSecurity(t *testing.T) {
    families := []string{
        "household",
        "business_client",
        "company",
        "recruiter",
        "solo",
        "duo",
        "small_team",
    }

    for _, family := range families {
        t.Run(family, func(t *testing.T) {
            repo := &purposeAuthorizationRepository{
                family: family,
            }

            service := &Service{repo: repo}

            err := service.authorizeIdempotentRetry(
                context.Background(),
                7,
                CreateJobRequest{
                    JobType: "domestic",
                    ListingType: "shift",
                },
            )

            if !errors.Is(err, ErrInvalidInput) {
                t.Fatalf("expected invalid input, got %v", err)
            }
        })
    }
}