package companyaccounts

import (
	"errors"
	"testing"
)

func TestCompanyOwnerIdentitySecurity(t *testing.T) {
	identities := []struct {
		name   string
		role   string
		family string
	}{
		{"solo", "cleaner", "solo"},
		{"duo", "cleaner", "duo"},
		{"small_team", "cleaner", "small_team"},
		{"company", "company", "company"},
		{"recruiter", "recruiter", "recruiter"},
		{"household", "client", "household"},
		{"business_client", "client", "business_client"},
		{"legacy_user", "user", ""},
		{"legacy_cleaner", "cleaner", ""},
		{"legacy_company", "company", ""},
		{"administrator", "admin", ""},
		{"invalid_role", "client", "company"},
	}

	types := []string{
		"duo",
		"small_team",
		"company",
	}

	statuses := []string{
		"active",
		"suspended",
	}

	for _, identity := range identities {
		for _, accountType := range types {
			for _, status := range statuses {
				name := identity.name + "/" +
					accountType + "/" + status

				t.Run(name, func(t *testing.T) {
					allowed := status == "active" &&
						identity.family == accountType &&
						((identity.role == "cleaner" &&
							accountType != "company") ||
							(identity.role == "company" &&
								accountType == "company"))

					err := authorizeCompanyOwnerIdentity(
						identity.role,
						identity.family,
						status,
						accountType,
					)

					if allowed {
						if err != nil {
							t.Fatalf("expected authorization: %v", err)
						}
						return
					}

					if !errors.Is(err, ErrForbidden) {
						t.Fatalf("expected forbidden, got %v", err)
					}
				})
			}
		}
	}
}
