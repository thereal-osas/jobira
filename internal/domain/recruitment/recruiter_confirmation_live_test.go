package recruitment

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"os"
	"testing"
	"time"

	_ "github.com/lib/pq"
)

func TestLiveRecruiterConfirmationSecurity(t *testing.T) {
	if os.Getenv("JOBIRA_LIVE_RECRUITER_TEST") != "1" {
		t.Skip("live recruiter validation disabled")
	}

	db, err := sql.Open(
		"postgres",
		os.Getenv("JOBIRA_IDENTITY_TEST_DATABASE_URL"),
	)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()

	ctx, cancel := context.WithTimeout(
		context.Background(), 120*time.Second,
	)
	defer cancel()

	var name string
	var port, version int
	var dirty bool

	err = db.QueryRowContext(ctx, `
        SELECT current_database(), inet_server_port(),
               version, dirty
        FROM public.schema_migrations
    `).Scan(&name, &port, &version, &dirty)

	if err != nil ||
		(name != "jobira_identity_test" && name != "jobira_talent_test_20261212182541") ||
		port != 5433 ||
		(version != 54 && version != 77 && version != 78) ||
		dirty {
		t.Fatalf("unsafe database: %s %d %d %v %v",
			name, port, version, dirty, err)
	}

	repo := NewSQLRepository(db)

	for _, family := range []string{"company", "recruiter"} {
		t.Run(family, func(t *testing.T) {
			var users, companies, jobs, applications []uint

			t.Cleanup(func() {
				cleanupCtx, cancel := context.WithTimeout(
					context.Background(), 30*time.Second,
				)
				defer cancel()

				exec := func(query string, id uint) {
					if _, err := db.ExecContext(
						cleanupCtx, query, id,
					); err != nil {
						t.Errorf("fixture cleanup: %v", err)
					}
				}

				for _, id := range applications {
					exec(`DELETE FROM recruitment_xp_outbox
                        WHERE hiring_outcome_id IN (
                            SELECT id FROM recruitment_hiring_outcomes
                            WHERE application_id = $1
                        )`, id)
					exec(`DELETE FROM recruitment_hiring_outcomes
                        WHERE application_id = $1`, id)
					exec(`DELETE FROM applications WHERE id = $1`, id)
				}

				for _, id := range jobs {
					exec(`DELETE FROM jobs WHERE id = $1`, id)
				}

				for _, id := range companies {
					exec(`DELETE FROM company_members
                        WHERE company_id = $1`, id)
					exec(`DELETE FROM companies WHERE id = $1`, id)
				}

				for _, id := range users {
					exec(`DELETE FROM users WHERE id = $1`, id)
				}
			})

			createUser := func(role, accountFamily string) uint {
				t.Helper()
				var id uint

				err := db.QueryRowContext(ctx, `
                    INSERT INTO users (
                        full_name, email, password_hash,
                        role, account_family, account_status
                    )
                    VALUES (
                        'Recruitment security fixture',
                        $1, 'fixture', $2, $3, 'active'
                    )
                    RETURNING id
                `, fmt.Sprintf(
					"recruitment-security-%d@example.invalid",
					time.Now().UnixNano(),
				), role, accountFamily).Scan(&id)

				if err != nil {
					t.Fatal(err)
				}

				users = append(users, id)
				return id
			}

			owner := createUser(family, family)
			candidate := createUser("cleaner", "solo")
			outsider := createUser("recruiter", "recruiter")

			var companyID uint

			err := db.QueryRowContext(ctx, `
                INSERT INTO companies (
                    owner_id, account_type, name, description,
                    created_at, updated_at
                )
                VALUES ($1, $2, 'Recruitment fixture', '',
                        NOW(), NOW())
                RETURNING id
            `, owner, family).Scan(&companyID)

			if err != nil {
				t.Fatal(err)
			}

			companies = append(companies, companyID)

			_, err = db.ExecContext(ctx, `
                INSERT INTO company_members (
                    company_id, user_id, role, status
                )
                VALUES ($1, $2, 'owner', 'active')
            `, companyID, owner)

			if err != nil {
				t.Fatal(err)
			}

			createApplication := func(t *testing.T, status string) uint {
				t.Helper()

				var jobID, appID uint

				err := db.QueryRowContext(ctx, `
                    INSERT INTO jobs (
                        client_id, company_id, title, description,
                        location, job_type, listing_type, job_purpose
                    )
                    VALUES (
                        $1, $2, 'Recruitment security fixture',
                        'Test only', 'London',
                        'domestic', 'job', 'recruitment'
                    )
                    RETURNING id
                `, owner, companyID).Scan(&jobID)

				if err != nil {
					t.Fatal(err)
				}

				jobs = append(jobs, jobID)

				err = db.QueryRowContext(ctx, `
                    INSERT INTO applications (
                        job_id, cleaner_id, cover_message, status
                    )
                    VALUES ($1, $2, 'Test only', $3)
                    RETURNING id
                `, jobID, candidate, status).Scan(&appID)

				if err != nil {
					t.Fatal(err)
				}

				applications = append(applications, appID)
				return appID
			}

			confirm := func(appID, workspaceID, actorID uint) error {
				_, err := repo.ConfirmAcceptedHireWithOutbox(
					ctx, appID, workspaceID, actorID,
					EmploymentType("full_time"),
				)
				return err
			}

			assertCounts := func(t *testing.T, appID uint, expected int) {
				t.Helper()

				var outcomes, outbox int

				err := db.QueryRowContext(ctx, `
                    SELECT
                        (SELECT COUNT(*)
                         FROM recruitment_hiring_outcomes
                         WHERE application_id = $1),
                        (SELECT COUNT(*)
                         FROM recruitment_xp_outbox
                         WHERE hiring_outcome_id IN (
                             SELECT id
                             FROM recruitment_hiring_outcomes
                             WHERE application_id = $1
                         ))
                `, appID).Scan(&outcomes, &outbox)

				if err != nil ||
					outcomes != expected ||
					outbox != expected {
					t.Fatalf(
						"expected %d outcomes and events; got %d/%d: %v",
						expected, outcomes, outbox, err,
					)
				}
			}

			t.Run("owner_confirmation", func(t *testing.T) {
				app := createApplication(t, "accepted")

				if err := confirm(app, companyID, owner); err != nil {
					t.Fatal(err)
				}

				assertCounts(t, app, 1)
			})

			t.Run("outsider_rejected", func(t *testing.T) {
				app := createApplication(t, "accepted")

				if err := confirm(app, companyID, outsider); !errors.Is(err, ErrHireNotConfirmable) {
					t.Fatalf("expected rejection, got %v", err)
				}

				assertCounts(t, app, 0)
			})

			t.Run("candidate_rejected", func(t *testing.T) {
				app := createApplication(t, "accepted")

				if err := confirm(app, companyID, candidate); !errors.Is(err, ErrHireNotConfirmable) {
					t.Fatalf("expected rejection, got %v", err)
				}

				assertCounts(t, app, 0)
			})

			t.Run("pending_application_rejected", func(t *testing.T) {
				app := createApplication(t, "pending")

				if err := confirm(app, companyID, owner); !errors.Is(err, ErrHireNotConfirmable) {
					t.Fatalf("expected rejection, got %v", err)
				}

				assertCounts(t, app, 0)
			})

			t.Run("wrong_workspace_rejected", func(t *testing.T) {
				app := createApplication(t, "accepted")

				if err := confirm(app, companyID+1000000, owner); !errors.Is(err, ErrHireNotConfirmable) {
					t.Fatalf("expected rejection, got %v", err)
				}

				assertCounts(t, app, 0)
			})

			t.Run("duplicate_confirmation", func(t *testing.T) {
				app := createApplication(t, "accepted")

				if err := confirm(app, companyID, owner); err != nil {
					t.Fatal(err)
				}

				if err := confirm(app, companyID, owner); !errors.Is(err, ErrHireNotConfirmable) {
					t.Fatalf("expected duplicate rejection, got %v", err)
				}

				assertCounts(t, app, 1)
			})

			t.Run("concurrent_confirmation", func(t *testing.T) {
				app := createApplication(t, "accepted")

				start := make(chan struct{})
				results := make(chan error, 2)

				for i := 0; i < 2; i++ {
					go func() {
						<-start
						results <- confirm(app, companyID, owner)
					}()
				}

				close(start)

				successes, rejected := 0, 0

				for i := 0; i < 2; i++ {
					select {
					case err := <-results:
						if err == nil {
							successes++
						} else if errors.Is(
							err, ErrHireNotConfirmable,
						) {
							rejected++
						} else {
							t.Fatal(err)
						}
					case <-ctx.Done():
						t.Fatal(ctx.Err())
					}
				}

				if successes != 1 || rejected != 1 {
					t.Fatalf("success=%d rejected=%d",
						successes, rejected)
				}

				assertCounts(t, app, 1)
			})
		})
	}
}
