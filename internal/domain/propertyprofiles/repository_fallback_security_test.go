package propertyprofiles

import (
    "context"
    "errors"
    "testing"
)

type missingPropertyResolverRepository struct {
    Repository
}

func TestMissingPropertyResolverSecurity(t *testing.T) {
    service := &Service{
        repo: &missingPropertyResolverRepository{},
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
            err := service.authorizePropertyPurpose(
                context.Background(),
                7,
                nil,
                purpose,
                "house",
            )

            if !errors.Is(err, ErrForbidden) {
                t.Fatalf("expected forbidden, got %v", err)
            }
        })
    }
}