package companyaccounts

import (
	"context"
	"errors"
	"testing"
)

func TestLiveAlternativeWorkspaceCreation(t *testing.T) {
	db := newOwnerIdentityLiveDB(t)
	repo := &SQLRepository{db: db}

	cases := []struct {
		role    string
		family  string
		allowed bool
	}{
		{"recruiter", "recruiter", true},
		{"company", "company", false},
		{"cleaner", "solo", false},
		{"cleaner", "duo", false},
		{"cleaner", "small_team", false},
		{"client", "household", false},
		{"client", "business_client", false},
		{"user", "", false},
	}

	for _, tc := range cases {
		name := tc.family
		if name == "" {
			name = "legacy"
		}

		t.Run(name, func(t *testing.T) {
			id := createOwnerIdentityFixture(
				t, db, tc.role, tc.family,
			)

			company := &Company{
				OwnerID:     id,
				AccountType: "recruiter",
				Name:        "Alternative workspace security",
			}

			err := repo.CreateCompany(
				context.Background(), company,
			)

			if tc.allowed {
				if err != nil {
					t.Fatal(err)
				}

				var members int
				err = db.QueryRow(`
                    SELECT COUNT(*)
                    FROM company_members
                    WHERE company_id = $1
                      AND user_id = $2
                      AND role = 'owner'
                      AND status = 'active'
                `, company.ID, id).Scan(&members)

				if err != nil || members != 1 {
					t.Fatalf(
						"owner membership missing: %d, %v",
						members, err,
					)
				}
			} else if !errors.Is(err, ErrForbidden) {
				t.Fatalf("expected forbidden, got %v", err)
			}

			var count int
			err = db.QueryRow(`
                SELECT COUNT(*)
                FROM companies
                WHERE owner_id = $1
            `, id).Scan(&count)

			expected := 0
			if tc.allowed {
				expected = 1
			}

			if err != nil || count != expected {
				t.Fatalf(
					"expected %d workspaces, got %d, %v",
					expected, count, err,
				)
			}
		})
	}
}
