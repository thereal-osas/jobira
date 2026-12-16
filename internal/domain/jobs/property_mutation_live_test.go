package jobs_test

import (
	"context"
	"errors"
	"reflect"
	"testing"
	"time"

	"github.com/rodrigueghenda/jobira/internal/domain/companyaccounts"
	"github.com/rodrigueghenda/jobira/internal/domain/jobs"
	"github.com/rodrigueghenda/jobira/internal/domain/propertyprofiles"
)

func TestLivePropertyMutationSecurity(t *testing.T) {
	cases := []struct {
		name        string
		actor       uint
		role        string
		original    uint
		replacement uint
		forbidden   bool
	}{
		{
			"company_owner_replacement",
			101, "company", 301, 304, false,
		},
		{
			"authorized_manager_replacement",
			102, "cleaner", 301, 304, false,
		},
		{
			"administrator_replacement",
			106, "admin", 301, 304, false,
		},
		{
			"owner_removes_property",
			101, "company", 301, 0, false,
		},
		{
			"owner_adds_property",
			101, "company", 0, 304, false,
		},
		{
			"cross_workspace_property_denied",
			106, "admin", 301, 302, true,
		},
		{
			"inactive_property_denied",
			106, "admin", 301, 303, true,
		},
		{
			"missing_property_denied",
			106, "admin", 301, 999999, true,
		},
		{
			"incompatible_property_purpose_denied",
			106, "admin", 301, 305, true,
		},
		{
			"revoked_manager_denied",
			104, "cleaner", 301, 304, true,
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			db := prepareWorkspaceMutation(t)

			var database, schema string

			if err := db.QueryRow(`
                SELECT current_database(), current_schema()
            `).Scan(&database, &schema); err != nil {
				t.Fatal(err)
			}

			if database != "jobira_talent_test_20261212182541" ||
				schema == "" || schema == "public" {
				t.Fatal("unsafe property fixture schema")
			}

			postingFailureExec(t, db, `
                CREATE TABLE cleaner_profiles
                (LIKE public.cleaner_profiles INCLUDING ALL)
            `)

			postingFailureExec(t, db, `
                CREATE TABLE cleaner_reputation
                (LIKE public.cleaner_reputation INCLUDING ALL)
            `)

			postingFailureExec(t, db, `
                INSERT INTO company_members (
                    company_id, user_id, role, status
                )
                VALUES
                    (201, 101, 'owner', 'active'),
                    (202, 105, 'owner', 'active'),
                    (203, 107, 'owner', 'active')
            `)

			ctx, cancel := context.WithTimeout(
				context.Background(),
				30*time.Second,
			)
			defer cancel()

			postingFailureExec(t, db, `
                INSERT INTO property_profiles (
                    id, owner_user_id, company_id,
                    name, property_type, address_line_1,
                    city, postcode, property_purpose, is_active
                )
                VALUES
                (
                    304, 101, 201,
                    'Replacement office', 'office',
                    'Fixture address', 'London', 'E1 1AA',
                    'commercial_cleaning', true
                ),
                (
                    305, 101, 201,
                    'Rental property', 'house',
                    'Fixture address', 'London', 'E1 1AA',
                    'rental_cleaning', true
                )
            `)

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

			var originalProperty any

			if tc.original != 0 {
				originalProperty = tc.original
			}

			var jobID uint

			err := db.QueryRowContext(ctx, `
                INSERT INTO jobs (
                    client_id, company_id, property_id,
                    title, description, location,
                    job_type, listing_type, job_purpose,
                    budget, status, created_at, updated_at
                )
                VALUES (
                    101, 201, $1,
                    'Original title', 'Fixture description',
                    'London', 'commercial', 'shift',
                    'commercial_cleaning',
                    100, 'open', NOW(), NOW()
                )
                RETURNING id
            `, originalProperty).Scan(&jobID)

			if err != nil {
				t.Fatal(err)
			}

			original, err := repo.GetByID(ctx, jobID)
			if err != nil {
				t.Fatal(err)
			}

			snapshot := func() string {
				t.Helper()

				var state string

				err := db.QueryRowContext(ctx, `
                    SELECT json_build_array(
                        (SELECT json_agg(u ORDER BY u.id)
                         FROM user_usage u),
                        (SELECT json_agg(d ORDER BY d.id)
                         FROM user_daily_access d),
                        (SELECT json_agg(p ORDER BY p.id)
                         FROM job_posting_payments p),
                        (SELECT json_agg(pr ORDER BY pr.id)
                         FROM property_profiles pr)
                    )::text
                `).Scan(&state)

				if err != nil {
					t.Fatal(err)
				}

				return state
			}

			before := snapshot()

			var replacement *uint

			if tc.replacement != 0 {
				value := tc.replacement
				replacement = &value
			}

			req := jobs.UpdateJobRequest{
				PropertyID: jobs.OptionalPropertyID{
					Present: true,
					Value:   replacement,
				},
				Title:       "Updated property job",
				Description: original.Description,
				Location:    original.Location,
				JobType:     original.JobType,
				ListingType: original.ListingType,
				Budget:      original.Budget,
				Status:      original.Status,
			}

			result, err := service.Update(
				ctx,
				jobID,
				tc.actor,
				tc.role,
				req,
			)

			if tc.forbidden {
				if !errors.Is(err, jobs.ErrForbidden) {
					t.Fatalf(
						"expected forbidden, got %v",
						err,
					)
				}

				if result != nil {
					t.Fatal("rejected update returned a job")
				}
			} else {
				if err != nil {
					t.Fatalf(
						"authorized property update failed: %v",
						err,
					)
				}

				if result == nil {
					t.Fatal("successful update returned nil")
				}

				if !reflect.DeepEqual(
					result.PropertyID,
					replacement,
				) {
					t.Fatal("incorrect returned property association")
				}
			}

			persisted, err := repo.GetByID(ctx, jobID)
			if err != nil {
				t.Fatal(err)
			}

			expected := *original

			if !tc.forbidden {
				expected.PropertyID = replacement
				expected.Title = req.Title

				if !persisted.UpdatedAt.After(
					original.UpdatedAt,
				) {
					t.Fatal("record version did not advance")
				}

				expected.UpdatedAt = persisted.UpdatedAt

				if !persisted.UpdatedAt.Equal(
					result.UpdatedAt,
				) {
					t.Fatal("returned version differs from database")
				}
			}

			if !reflect.DeepEqual(&expected, persisted) {
				t.Fatalf(
					"unexpected mutation: expected=%+v actual=%+v",
					expected, *persisted,
				)
			}

			if before != snapshot() {
				t.Fatal(
					"job mutation changed property records, usage or payment counters",
				)
			}
		})
	}
}
