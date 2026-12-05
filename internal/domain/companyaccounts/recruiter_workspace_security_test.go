package companyaccounts

import (
	"errors"
	"testing"
)

func TestRecruiterWorkspaceOwnerIsolation(t *testing.T) {
	identities := []struct {
		role   string
		family string
	}{
		{"cleaner", "solo"},
		{"cleaner", "duo"},
		{"cleaner", "small_team"},
		{"company", "company"},
		{"recruiter", "recruiter"},
		{"client", "household"},
		{"client", "business_client"},
		{"admin", ""},
		{"user", ""},
		{"company", "recruiter"},
		{"recruiter", "company"},
		{"recruiter", ""},
	}

	workspaces := []string{
		"duo",
		"small_team",
		"company",
		"recruiter",
	}

	statuses := []string{
		"active",
		"suspended",
		"inactive",
	}

	for _, identity := range identities {
		for _, workspace := range workspaces {
			for _, status := range statuses {
				name := identity.role + "_" +
					identity.family + "/" +
					workspace + "/" + status

				t.Run(name, func(t *testing.T) {
					allowed := false

					if status == "active" &&
						identity.family == workspace {

						switch workspace {
						case "duo", "small_team":
							allowed = identity.role == "cleaner"
						case "company", "recruiter":
							allowed = identity.role == workspace
						}
					}

					err := authorizeCompanyOwnerIdentity(
						identity.role,
						identity.family,
						status,
						workspace,
					)

					if allowed {
						if err != nil {
							t.Fatalf(
								"valid workspace owner rejected: %v",
								err,
							)
						}
						return
					}

					if !errors.Is(err, ErrForbidden) {
						t.Fatalf(
							"expected forbidden, got %v",
							err,
						)
					}
				})
			}
		}
	}
}
