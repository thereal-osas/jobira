package jobs_test

import (
	"context"
	"database/sql"
	"errors"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/rodrigueghenda/jobira/internal/domain/jobs"
)

func TestLiveMutationFirstConcurrency(t *testing.T) {
	cases := []struct {
		name     string
		actor    uint
		revoke   string
		deletion bool
	}{
		{
			"manager_membership_update",
			102,
			"UPDATE company_members SET status='inactive' WHERE company_id=201 AND user_id=102",
			false,
		},
		{
			"manager_membership_delete",
			102,
			"UPDATE company_members SET status='inactive' WHERE company_id=201 AND user_id=102",
			true,
		},
		{
			"manager_demotion",
			102,
			"UPDATE company_members SET role='cleaner' WHERE company_id=201 AND user_id=102",
			false,
		},
		{
			"owner_suspension_update",
			101,
			"UPDATE users SET account_status='suspended' WHERE id=101",
			false,
		},
		{
			"owner_suspension_delete",
			101,
			"UPDATE users SET account_status='suspended' WHERE id=101",
			true,
		},
		{
			"property_deactivation",
			101,
			"UPDATE property_profiles SET is_active=false WHERE id=301",
			false,
		},
		{
			"property_workspace_transfer",
			101,
			"UPDATE property_profiles SET company_id=203, owner_user_id=107 WHERE id=301",
			false,
		},
		{
			"administrator_suspension",
			106,
			"UPDATE users SET account_status='suspended' WHERE id=106",
			false,
		},
		{
			"administrator_publishing_owner_suspension",
			106,
			"UPDATE users SET account_status='suspended' WHERE id=101",
			false,
		},
		{
			"manager_account_suspension",
			102,
			"UPDATE users SET account_status='suspended' WHERE id=102",
			false,
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			db := prepareWorkspaceMutation(t)

			ctx, cancel := context.WithTimeout(
				context.Background(), 45*time.Second,
			)
			defer cancel()

			var database, schema string

			err := db.QueryRowContext(ctx, `
                SELECT current_database(), current_schema()
            `).Scan(&database, &schema)

			if err != nil ||
				database != "jobira_talent_test_20261212182541" ||
				!strings.HasPrefix(schema, "posting_failure_test_") {
				t.Fatalf("unsafe mutation-first fixture: %v", err)
			}

			repo := jobs.NewSQLRepository(db)

			insertJob := func() uint {
				t.Helper()

				var id uint

				err := db.QueryRowContext(ctx, `
                    INSERT INTO jobs (
                        client_id, company_id, property_id,
                        title, description, location,
                        job_type, listing_type, job_purpose,
                        budget, status, created_at, updated_at
                    )
                    VALUES (
                        101, 201, 301,
                        'Original title', 'Fixture description',
                        'London', 'commercial', 'shift',
                        'commercial_cleaning',
                        100, 'open', NOW(), NOW()
                    )
                    RETURNING id
                `).Scan(&id)

				if err != nil {
					t.Fatal(err)
				}

				return id
			}

			jobID := insertJob()
			secondID := insertJob()

			original, err := repo.GetByID(ctx, jobID)
			if err != nil {
				t.Fatal(err)
			}

			secondOriginal, err := repo.GetByID(ctx, secondID)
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
                         FROM job_posting_payments p)
                    )::text
                `).Scan(&state)

				if err != nil {
					t.Fatal(err)
				}

				return state
			}

			before := snapshot()

			gate, err := db.BeginTx(ctx, nil)
			if err != nil {
				t.Fatal(err)
			}
			defer gate.Rollback()

			var gatePID int

			err = gate.QueryRowContext(ctx, `
                SELECT pg_backend_pid()
            `).Scan(&gatePID)

			if err != nil {
				t.Fatal(err)
			}

			if _, err := gate.ExecContext(ctx, `
                SELECT pg_advisory_xact_lock(21471, $1)
            `, gatePID); err != nil {
				t.Fatal(err)
			}

			// The trigger exists only in the isolated test schema.
			// It pauses the actual repository write after authorization.

			_, err = db.ExecContext(ctx, `
                CREATE FUNCTION mutation_first_gate()
                RETURNS trigger
                LANGUAGE plpgsql
                AS $body$
                BEGIN
                    PERFORM pg_advisory_xact_lock(
                        21471,
                        TG_ARGV[0]::integer
                    );

                    IF TG_OP = 'DELETE' THEN
                        RETURN OLD;
                    END IF;

                    RETURN NEW;
                END;
                $body$
            `)

			if err != nil {
				t.Fatal(err)
			}

			_, err = db.ExecContext(ctx, `
                DO $body$
                BEGIN
                    IF current_database() <> 'jobira_talent_test_20261212182541'
                       OR current_schema() NOT LIKE 'posting_failure_test_%'
                    THEN
                        RAISE EXCEPTION 'unsafe trigger target';
                    END IF;
                END;
                $body$
            `)

			if err != nil {
				t.Fatal(err)
			}

			var triggerSQL string

			err = db.QueryRowContext(ctx, `
                SELECT format(
                    'CREATE TRIGGER mutation_first_gate_trigger
                     BEFORE UPDATE OR DELETE ON %I.jobs
                     FOR EACH ROW EXECUTE FUNCTION
                     %I.mutation_first_gate(%L)',
                    current_schema(),
                    current_schema(),
                    $1::integer
                )
            `, gatePID).Scan(&triggerSQL)

			if err != nil {
				t.Fatal(err)
			}

			if _, err := db.ExecContext(ctx, triggerSQL); err != nil {
				t.Fatal(err)
			}

			candidate := *original
			candidate.Title = "Authorized mutation first"

			mutationDone := make(chan error, 1)

			go func() {
				if tc.deletion {
					mutationDone <- repo.DeleteAs(
						ctx, tc.actor, jobID,
					)
					return
				}

				mutationDone <- repo.UpdateProtectedAs(
					ctx, tc.actor, &candidate,
					original.Status,
					original.UpdatedAt,
					true,
				)
			}()

			waitForBlocker := func(
				blocker int,
				finished <-chan error,
			) int {
				t.Helper()

				ticker := time.NewTicker(20 * time.Millisecond)
				defer ticker.Stop()

				timer := time.NewTimer(10 * time.Second)
				defer timer.Stop()

				for {
					select {
					case early := <-finished:
						t.Fatalf(
							"operation completed before expected lock: %v",
							early,
						)

					case <-timer.C:
						t.Fatalf(
							"lock contention not observed for blocker %d",
							blocker,
						)

					case <-ctx.Done():
						t.Fatal(ctx.Err())

					case <-ticker.C:
						var waiter int

						err := db.QueryRowContext(ctx, `
                            SELECT pid
                            FROM pg_catalog.pg_stat_activity
                            WHERE datname = current_database()
                              AND $1 = ANY(
                                  pg_catalog.pg_blocking_pids(pid)
                              )
                            LIMIT 1
                        `, blocker).Scan(&waiter)

						if errors.Is(err, sql.ErrNoRows) {
							continue
						}

						if err != nil {
							t.Fatal(err)
						}

						if waiter == 0 || waiter == blocker {
							t.Fatal("invalid lock evidence")
						}

						return waiter
					}
				}
			}

			mutationPID := waitForBlocker(
				gatePID, mutationDone,
			)

			t.Logf(
				"MUTATION GATE VERIFIED: gate=%d mutation=%d",
				gatePID, mutationPID,
			)

			revokeDone := make(chan error, 1)

			go func() {
				tx, err := db.BeginTx(ctx, nil)
				if err != nil {
					revokeDone <- err
					return
				}
				defer tx.Rollback()

				result, err := tx.ExecContext(ctx, tc.revoke)
				if err != nil {
					revokeDone <- err
					return
				}

				affected, err := result.RowsAffected()
				if err != nil {
					revokeDone <- err
					return
				}

				if affected != 1 {
					revokeDone <- errors.New(
						"revocation did not affect exactly one row",
					)
					return
				}

				revokeDone <- tx.Commit()
			}()

			revokePID := waitForBlocker(
				mutationPID, revokeDone,
			)

			t.Logf(
				"REVOCATION WAIT VERIFIED: mutation=%d revocation=%d",
				mutationPID, revokePID,
			)

			if err := gate.Commit(); err != nil {
				t.Fatal(err)
			}

			await := func(done <-chan error) {
				t.Helper()

				select {
				case err := <-done:
					if err != nil {
						t.Fatal(err)
					}
				case <-ctx.Done():
					t.Fatal(ctx.Err())
				}
			}

			await(mutationDone)
			await(revokeDone)

			persisted, err := repo.GetByID(ctx, jobID)

			if tc.deletion {
				if !errors.Is(err, jobs.ErrJobNotFound) {
					t.Fatalf(
						"authorized deletion not persisted: %v",
						err,
					)
				}
			} else {
				if err != nil {
					t.Fatal(err)
				}

				expected := *original
				expected.Title = candidate.Title
				expected.UpdatedAt = persisted.UpdatedAt

				if !persisted.UpdatedAt.After(original.UpdatedAt) {
					t.Fatal("mutation version did not advance")
				}

				if !reflect.DeepEqual(&expected, persisted) {
					t.Fatal("unexpected authorized mutation state")
				}

				if !candidate.UpdatedAt.Equal(persisted.UpdatedAt) {
					t.Fatal("returned mutation version mismatch")
				}
			}

			t.Log("AUTHORIZED FIRST MUTATION COMMITTED")

			// Remove the test gate before checking post-revocation access.

			_, err = db.ExecContext(ctx, `
                DROP TRIGGER mutation_first_gate_trigger ON jobs
            `)

			if err != nil {
				t.Fatal(err)
			}

			secondCandidate := *secondOriginal
			secondCandidate.Title = "Unauthorized second mutation"

			if tc.deletion {
				err = repo.DeleteAs(
					ctx, tc.actor, secondID,
				)
			} else {
				err = repo.UpdateProtectedAs(
					ctx, tc.actor, &secondCandidate,
					secondOriginal.Status,
					secondOriginal.UpdatedAt,
					true,
				)
			}

			if !errors.Is(err, jobs.ErrForbidden) {
				t.Fatalf(
					"post-revocation mutation must be forbidden: %v",
					err,
				)
			}

			secondPersisted, err := repo.GetByID(ctx, secondID)
			if err != nil {
				t.Fatal(err)
			}

			if !reflect.DeepEqual(secondOriginal, secondPersisted) {
				t.Fatal("rejected mutation changed persisted job")
			}

			if !secondCandidate.UpdatedAt.Equal(
				secondOriginal.UpdatedAt,
			) {
				t.Fatal("rejected mutation changed candidate version")
			}

			if before != snapshot() {
				t.Fatal("usage or payment counters changed")
			}

			t.Log("POST REVOCATION MUTATION DENIED")
		})
	}
}
