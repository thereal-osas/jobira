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

func TestLiveConcurrentPermissionRevocation(t *testing.T) {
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
		for _, commit := range []bool{true, false} {
			suffix := "_rollback"
			if commit {
				suffix = "_commit"
			}

			t.Run(tc.name+suffix, func(t *testing.T) {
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
					t.Fatalf("unsafe concurrency fixture: %v", err)
				}

				repo := jobs.NewSQLRepository(db)

				var jobID uint

				err = db.QueryRowContext(ctx, `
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
                `).Scan(&jobID)

				if err != nil {
					t.Fatal(err)
				}

				original, err := repo.GetByID(ctx, jobID)
				if err != nil {
					t.Fatal(err)
				}

				candidate := *original
				candidate.Title = "Concurrent updated title"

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

				revocation, err := db.BeginTx(
					ctx, &sql.TxOptions{
						Isolation: sql.LevelReadCommitted,
					},
				)

				if err != nil {
					t.Fatal(err)
				}

				defer revocation.Rollback()

				var blockerPID int

				err = revocation.QueryRowContext(ctx, `
                    SELECT pg_backend_pid()
                `).Scan(&blockerPID)

				if err != nil {
					t.Fatal(err)
				}

				result, err := revocation.ExecContext(
					ctx, tc.revoke,
				)

				if err != nil {
					t.Fatal(err)
				}

				affected, err := result.RowsAffected()

				if err != nil || affected != 1 {
					t.Fatalf(
						"revocation affected %d rows: %v",
						affected, err,
					)
				}

				finished := make(chan error, 1)

				go func() {
					if tc.deletion {
						finished <- repo.DeleteAs(
							ctx, tc.actor, jobID,
						)
						return
					}

					finished <- repo.UpdateProtectedAs(
						ctx, tc.actor, &candidate,
						original.Status,
						original.UpdatedAt,
						true,
					)
				}()

				ticker := time.NewTicker(20 * time.Millisecond)
				defer ticker.Stop()

				deadline := time.NewTimer(10 * time.Second)
				defer deadline.Stop()

				blocked := false
				var waitingPID int

				for !blocked {
					select {
					case early := <-finished:
						t.Fatalf(
							"mutation completed before revocation resolved: %v",
							early,
						)

					case <-deadline.C:
						t.Fatal("database lock contention not observed")

					case <-ctx.Done():
						t.Fatal(ctx.Err())

					case <-ticker.C:
						err := db.QueryRowContext(ctx, `
                            SELECT pid
                            FROM pg_catalog.pg_stat_activity
                            WHERE datname = current_database()
                              AND $1 = ANY(
                                  pg_catalog.pg_blocking_pids(pid)
                              )
                            LIMIT 1
                        `, blockerPID).Scan(&waitingPID)

						if errors.Is(err, sql.ErrNoRows) {
							continue
						}

						if err != nil {
							t.Fatal(err)
						}

						blocked = true
					}
				}

				if waitingPID == blockerPID || waitingPID == 0 {
					t.Fatal("invalid blocking process evidence")
				}

				t.Logf(
					"LOCK CONTENTION VERIFIED: blocker=%d waiter=%d",
					blockerPID, waitingPID,
				)

				if commit {
					err = revocation.Commit()
				} else {
					err = revocation.Rollback()
				}

				if err != nil {
					t.Fatal(err)
				}

				var mutationErr error

				select {
				case mutationErr = <-finished:
				case <-ctx.Done():
					t.Fatal(ctx.Err())
				}

				if commit {
					if !errors.Is(mutationErr, jobs.ErrForbidden) {
						t.Fatalf(
							"expected forbidden after revocation, got %v",
							mutationErr,
						)
					}
				} else if mutationErr != nil {
					t.Fatalf(
						"mutation failed after rollback: %v",
						mutationErr,
					)
				}

				persisted, err := repo.GetByID(ctx, jobID)

				if !commit && tc.deletion {
					if !errors.Is(err, jobs.ErrJobNotFound) {
						t.Fatalf(
							"expected deleted job, got %v",
							err,
						)
					}
				} else {
					if err != nil {
						t.Fatal(err)
					}

					expected := *original

					if !commit {
						expected.Title = candidate.Title

						if !persisted.UpdatedAt.After(
							original.UpdatedAt,
						) {
							t.Fatal("version did not advance")
						}

						expected.UpdatedAt = persisted.UpdatedAt

						if !candidate.UpdatedAt.Equal(
							persisted.UpdatedAt,
						) {
							t.Fatal("returned version mismatch")
						}
					} else if !candidate.UpdatedAt.Equal(
						original.UpdatedAt,
					) {
						t.Fatal("rejected mutation changed candidate")
					}

					if !reflect.DeepEqual(&expected, persisted) {
						t.Fatalf(
							"unexpected persisted mutation: expected=%+v actual=%+v",
							expected, *persisted,
						)
					}
				}

				if before != snapshot() {
					t.Fatal("mutation changed usage or payment counters")
				}

				if commit {
					t.Log("REVOCATION COMMIT: MUTATION DENIED")
				} else {
					t.Log("REVOCATION ROLLBACK: MUTATION ALLOWED")
				}
			})
		}
	}
}
