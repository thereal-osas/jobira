package auth

import (
	"context"
	"errors"
	"testing"
)

func TestLiveLegacyMembershipEvidence(t *testing.T) {
	repo := newLiveIdentityRepository(t)

	cases := []struct {
		name          string
		memberRole    string
		status        string
		requestedRole string
		family        string
	}{
		{"active_cleaner_solo", "cleaner", "active", "cleaner", "solo"},
		{"active_cleaner_duo", "cleaner", "active", "cleaner", "duo"},
		{"active_cleaner_team", "cleaner", "active", "cleaner", "small_team"},
		{"active_admin_company", "admin", "active", "company", "company"},
		{"active_admin_recruiter", "admin", "active", "recruiter", "recruiter"},
		{"active_cleaner_household", "cleaner", "active", "client", "household"},
		{"active_cleaner_business", "cleaner", "active", "client", "business_client"},
		{"inactive_cleaner", "cleaner", "inactive", "cleaner", "solo"},
		{"inactive_admin", "admin", "inactive", "company", "company"},
		{"inactive_business", "cleaner", "inactive", "client", "business_client"},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			ctx := context.Background()

			owner := createLiveIdentityUser(
				t, repo, "company", "company",
			)

			member := createLiveIdentityUser(
				t, repo, "user", "",
			)

			var companyID uint

			err := repo.db.QueryRowContext(ctx, `
                INSERT INTO companies (
                    owner_id, name, account_type
                )
                VALUES ($1, 'Membership evidence fixture', 'company')
                RETURNING id
            `, owner.ID).Scan(&companyID)

			if err != nil {
				t.Fatal(err)
			}

			_, err = repo.db.ExecContext(ctx, `
                INSERT INTO company_members (
                    company_id, user_id, role, status
                )
                VALUES
                    ($1, $2, 'owner', 'active'),
                    ($1, $3, $4, $5)
            `,
				companyID,
				owner.ID,
				member.ID,
				tc.memberRole,
				tc.status,
			)

			if err != nil {
				t.Fatal(err)
			}

			err = repo.SelectLegacyAccountFamily(
				ctx,
				member.ID,
				tc.requestedRole,
				tc.family,
			)

			if !errors.Is(err, ErrAccountFamilyConflict) {
				t.Fatalf(
					"expected membership evidence conflict, got %v",
					err,
				)
			}

			saved, err := repo.GetUserByEmail(
				ctx, member.Email,
			)

			if err != nil {
				t.Fatal(err)
			}

			if saved.Role != "user" ||
				saved.AccountFamily != "" {
				t.Fatal("membership evidence bypassed")
			}

			var savedRole string
			var savedStatus string

			err = repo.db.QueryRowContext(ctx, `
                SELECT role, status
                FROM company_members
                WHERE company_id = $1
                  AND user_id = $2
            `,
				companyID,
				member.ID,
			).Scan(&savedRole, &savedStatus)

			if err != nil {
				t.Fatal(err)
			}

			if savedRole != tc.memberRole ||
				savedStatus != tc.status {
				t.Fatal("membership evidence was altered")
			}
		})
	}
}
