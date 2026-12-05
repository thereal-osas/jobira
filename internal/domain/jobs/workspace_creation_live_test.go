package jobs_test

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/rodrigueghenda/jobira/internal/domain/companyaccounts"
	"github.com/rodrigueghenda/jobira/internal/domain/jobs"
	"github.com/rodrigueghenda/jobira/internal/domain/propertyprofiles"
)

func TestLiveWorkspaceCreationSecurity(t *testing.T) {
	cases := []struct {
		name      string
		actor     uint
		property  uint
		operation string
		forbid    bool
	}{
		{"owner_creation", 101, 301, "create", false},
		{"manager_creation", 102, 301, "create", false},
		{"manager_retry", 102, 301, "retry", false},
		{"manager_duplicate", 102, 301, "duplicate", false},
		{"revoked_manager_retry", 102, 301, "revoke_retry", true},
		{"cleaner_denied", 103, 301, "create", true},
		{"inactive_manager_denied", 104, 301, "create", true},
		{"cross_workspace_property", 102, 302, "create", true},
		{"inactive_property", 102, 303, "create", true},
		{"missing_property", 102, 999999, "create", true},
		{"deactivated_property_retry", 102, 301, "deactivate_retry", true},
		{"suspended_manager_retry", 102, 301, "suspend_retry", true},
		{"suspended_owner_retry", 102, 301, "owner_suspend_retry", true},
		{"property_transfer_retry", 102, 301, "transfer_retry", true},
		{"changed_request_conflict", 102, 301, "conflict", true},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			db := prepareWorkspaceMutation(t)

			ctx, cancel := context.WithTimeout(
				context.Background(), 30*time.Second,
			)
			defer cancel()

			for _, table := range []string{
				"cleaner_profiles",
				"cleaner_reputation",
			} {
				if _, err := db.ExecContext(ctx,
					"CREATE TABLE "+table+
						" (LIKE public."+table+" INCLUDING ALL)",
				); err != nil {
					t.Fatal(err)
				}
			}

			if _, err := db.ExecContext(ctx, `
                INSERT INTO company_members (
                    company_id, user_id, role, status
                )
                VALUES
                    (201, 101, 'owner', 'active'),
                    (202, 105, 'owner', 'active'),
                    (203, 107, 'owner', 'active')
            `); err != nil {
				t.Fatal(err)
			}

			repo := jobs.NewSQLRepository(db)

			companyService := companyaccounts.NewService(
				companyaccounts.NewSQLRepository(db),
			)

			propertyService := propertyprofiles.NewService(
				propertyprofiles.NewSQLRepository(db),
			)

			service := jobs.NewService(
				repo, nil, nil, companyService,
			)

			service.SetPropertyAuthorizer(propertyService)

			companyID := uint(201)
			propertyID := tc.property
			key := "workspace-creation-security"

			req := jobs.CreateJobRequest{
				CompanyID:      &companyID,
				PropertyID:     &propertyID,
				Title:          "Workspace creation fixture",
				Description:    "Isolated creation security test",
				Location:       "London",
				JobType:        "commercial",
				ListingType:    "shift",
				JobPurpose:     "commercial_cleaning",
				Budget:         100,
				IdempotencyKey: &key,
			}

			countJobs := func() int {
				t.Helper()
				var count int

				if err := db.QueryRowContext(
					ctx, "SELECT COUNT(*) FROM jobs",
				).Scan(&count); err != nil {
					t.Fatal(err)
				}

				return count
			}

			snapshotCounters := func() string {
				t.Helper()

				var snapshot string

				err := db.QueryRowContext(ctx, `
                    SELECT jsonb_build_object(
                        'usage', (
                            SELECT COALESCE(
                                jsonb_agg(to_jsonb(u)
                                    ORDER BY u.user_id),
                                '[]'::jsonb
                            )
                            FROM user_usage u
                        ),
                        'daily', (
                            SELECT COALESCE(
                                jsonb_agg(to_jsonb(d)
                                    ORDER BY d.user_id, d.access_date),
                                '[]'::jsonb
                            )
                            FROM user_daily_access d
                        ),
                        'payments', (
                            SELECT COALESCE(
                                jsonb_agg(to_jsonb(p)
                                    ORDER BY p.id),
                                '[]'::jsonb
                            )
                            FROM job_posting_payments p
                        )
                    )::text
                `).Scan(&snapshot)

				if err != nil {
					t.Fatal(err)
				}

				return snapshot
			}

			countersBefore := snapshotCounters()
			expectedCount := countJobs()

			var result *jobs.Job
			var err error

			if tc.operation == "create" {
				result, err = service.Create(
					ctx, tc.actor, req,
				)

				if !tc.forbid {
					expectedCount++
				}
			} else {
				original, createErr := service.Create(
					ctx, tc.actor, req,
				)

				if createErr != nil || original == nil {
					t.Fatalf("initial creation failed: %v", createErr)
				}

				expectedCount++

				switch tc.operation {
				case "retry":
					result, err = service.Create(
						ctx, tc.actor, req,
					)

					if err == nil &&
						(result == nil || result.ID != original.ID) {
						t.Fatal("retry returned a different job")
					}

				case "duplicate":
					result, err = service.Duplicate(
						ctx, original.ID, tc.actor,
						"workspace-duplicate-security",
					)

					expectedCount++

					if err == nil &&
						(result == nil || result.ID == original.ID ||
							result.RepostedFromJobID == nil ||
							*result.RepostedFromJobID != original.ID) {
						t.Fatal("invalid duplicate result")
					}

				case "conflict":
					req.Title = "Conflicting request"
					result, err = service.Create(
						ctx, tc.actor, req,
					)

				default:
					var statement string

					switch tc.operation {
					case "revoke_retry":
						statement = `
                            UPDATE company_members
                            SET status = 'inactive'
                            WHERE company_id = 201
                              AND user_id = 102
                        `
					case "deactivate_retry":
						statement = `
                            UPDATE property_profiles
                            SET is_active = false
                            WHERE id = 301
                        `
					case "suspend_retry":
						statement = `
                            UPDATE users
                            SET account_status = 'suspended'
                            WHERE id = 102
                        `
					case "owner_suspend_retry":
						statement = `
                            UPDATE users
                            SET account_status = 'suspended'
                            WHERE id = 101
                        `
					case "transfer_retry":
						statement = `
                            UPDATE property_profiles
                            SET company_id = 203,
                                owner_user_id = 107
                            WHERE id = 301
                        `
					default:
						t.Fatal("unknown operation")
					}

					changed, updateErr := db.ExecContext(
						ctx, statement,
					)

					if updateErr != nil {
						t.Fatal(updateErr)
					}

					affected, affectedErr := changed.RowsAffected()

					if affectedErr != nil || affected != 1 {
						t.Fatalf("fixture mutation affected=%d err=%v",
							affected, affectedErr)
					}

					result, err = service.Create(
						ctx, tc.actor, req,
					)
				}
			}

			if tc.forbid {
				expectedErr := jobs.ErrForbidden

				if tc.operation == "conflict" {
					expectedErr = jobs.ErrIdempotencyConflict
				}

				if result != nil ||
					!errors.Is(err, expectedErr) {
					t.Fatalf("expected %v: result=%+v err=%v",
						expectedErr, result, err)
				}
			} else {
				if err != nil || result == nil {
					t.Fatalf("authorized operation failed: %v", err)
				}

				stored, readErr := repo.GetByID(ctx, result.ID)

				if readErr != nil {
					t.Fatal(readErr)
				}

				if stored.ClientID != tc.actor ||
					stored.CompanyID == nil ||
					*stored.CompanyID != companyID ||
					stored.PropertyID == nil ||
					*stored.PropertyID != propertyID ||
					stored.JobPurpose != req.JobPurpose {
					t.Fatal("incorrect persisted workspace identity")
				}
			}

			if actual := countJobs(); actual != expectedCount {
				t.Fatalf("job count=%d expected=%d",
					actual, expectedCount)
			}

			if snapshotCounters() != countersBefore {
				t.Fatal("unexpected usage or payment counter changes")
			}

			t.Log("WORKSPACE CREATION SECURITY VERIFIED")
		})
	}
}
