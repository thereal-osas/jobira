package bookingsecurity

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"os"
	"testing"
	"time"

	"github.com/lib/pq"
)

func TestIntegration_BookingPermissionConcurrency(t *testing.T) {
	dsn := os.Getenv("JOBIRA_TEST_DATABASE_URL")
	if dsn == "" {
		t.Fatal("JOBIRA_TEST_DATABASE_URL is required")
	}

	ctx, cancel := context.WithTimeout(
		context.Background(), 90*time.Second,
	)
	defer cancel()

	adminDB, err := sql.Open("postgres", dsn)
	if err != nil {
		t.Fatal(err)
	}
	defer adminDB.Close()

	var databaseName string

	if err := adminDB.QueryRowContext(
		ctx, "SELECT current_database()",
	).Scan(&databaseName); err != nil {
		t.Fatal(err)
	}

	if databaseName != "jobira_test" {
		t.Fatalf("refusing database %q", databaseName)
	}

	tests := []struct {
		name     string
		mutation string
	}{
		{
			"membership_removed",
			`DELETE FROM company_members
             WHERE company_id = 40 AND user_id = 10`,
		},
		{
			"membership_demoted",
			`UPDATE company_members SET role = 'cleaner'
             WHERE company_id = 40 AND user_id = 10`,
		},
		{
			"membership_suspended",
			`UPDATE company_members SET status = 'inactive'
             WHERE company_id = 40 AND user_id = 10`,
		},
		{
			"company_ownership_transferred",
			`UPDATE companies SET owner_id = 11
             WHERE id = 40`,
		},
		{
			"property_deactivated",
			`UPDATE property_profiles SET is_active = FALSE
             WHERE id = 50`,
		},
		{
			"job_attribution_changed",
			`UPDATE jobs SET property_id = NULL
             WHERE id = 30`,
		},
		{
			"cleaner_deleted",
			`DELETE FROM users WHERE id = 20`,
		},
	}

	for _, tt := range tests {
		for _, revokeFirst := range []bool{false, true} {
			order := "authorization_first"
			if revokeFirst {
				order = "revocation_first"
			}

			t.Run(tt.name+"/"+order, func(t *testing.T) {
				schema := fmt.Sprintf(
					"booking_security_%d",
					time.Now().UnixNano(),
				)

				if _, err := adminDB.ExecContext(
					ctx,
					"CREATE SCHEMA "+pq.QuoteIdentifier(schema),
				); err != nil {
					t.Fatal(err)
				}

				t.Cleanup(func() {
					cleanupCtx, cleanupCancel :=
						context.WithTimeout(
							context.Background(),
							10*time.Second,
						)
					defer cleanupCancel()

					if _, err := adminDB.ExecContext(
						cleanupCtx,
						"DROP SCHEMA IF EXISTS "+
							pq.QuoteIdentifier(schema)+" CASCADE",
					); err != nil {
						t.Errorf("schema cleanup: %v", err)
					}
				})

				testDSN, err := pq.ParseURL(dsn)
				if err != nil {
					testDSN = dsn
				}

				testDSN += " search_path=" + schema

				db, err := sql.Open("postgres", testDSN)
				if err != nil {
					t.Fatal(err)
				}
				defer db.Close()

				db.SetMaxOpenConns(4)

				_, err = db.ExecContext(ctx, `
                    CREATE TABLE users (
                id BIGINT PRIMARY KEY,
                account_status TEXT NOT NULL DEFAULT 'active'
            );

                    CREATE TABLE companies (
                        id BIGINT PRIMARY KEY,
                        owner_id BIGINT NOT NULL
                            REFERENCES users(id)
                    );

                    CREATE TABLE company_members (
                        company_id BIGINT NOT NULL
                            REFERENCES companies(id),
                        user_id BIGINT NOT NULL
                            REFERENCES users(id),
                        role TEXT NOT NULL,
                        status TEXT NOT NULL,
                        PRIMARY KEY (company_id, user_id)
                    );

                    CREATE TABLE property_profiles (
                        id BIGINT PRIMARY KEY,
                        owner_user_id BIGINT NOT NULL
                            REFERENCES users(id),
                        company_id BIGINT
                            REFERENCES companies(id),
                        is_active BOOLEAN NOT NULL
                    );

                    CREATE TABLE jobs (
                        id BIGINT PRIMARY KEY,
                        client_id BIGINT NOT NULL
                            REFERENCES users(id),
                        company_id BIGINT
                            REFERENCES companies(id),
                        property_id BIGINT
                            REFERENCES property_profiles(id)
                    );

                    INSERT INTO users VALUES (10), (11), (20);
                    INSERT INTO companies VALUES (40, 10);

                    INSERT INTO company_members
                    VALUES (40, 10, 'owner', 'active');

                    INSERT INTO property_profiles
                    VALUES (50, 10, 40, TRUE);

                    INSERT INTO jobs
                    VALUES (30, 10, 40, 50);
                `)

				if err != nil {
					t.Fatal(err)
				}

				companyID := uint(40)
				propertyID := uint(50)

				authorize := func(tx *sql.Tx) error {
					if err := LockBookingUsers(
						ctx, tx, 10, 20,
					); err != nil {
						return err
					}

					if err := LockPermissions(
						ctx, tx, 10,
						&companyID, &propertyID,
					); err != nil {
						return err
					}

					return LockJobAttribution(
						ctx, tx, 30, 10,
						&companyID, &propertyID,
					)
				}

				begin := func() *sql.Tx {
					t.Helper()

					tx, err := db.BeginTx(
						ctx,
						&sql.TxOptions{
							Isolation: sql.LevelReadCommitted,
						},
					)

					if err != nil {
						t.Fatal(err)
					}

					return tx
				}

				assertLockTimeout := func(err error) {
					t.Helper()

					var pqErr *pq.Error

					if !errors.As(err, &pqErr) ||
						string(pqErr.Code) != "55P03" {
						t.Fatalf(
							"expected PostgreSQL lock timeout, got %v",
							err,
						)
					}
				}

				// Confirm the initial fixture is authorized.
				baseline := begin()
				defer baseline.Rollback()

				if err := authorize(baseline); err != nil {
					t.Fatalf("initial authorization: %v", err)
				}

				if err := baseline.Commit(); err != nil {
					t.Fatal(err)
				}

				first := begin()
				defer first.Rollback()

				if revokeFirst {
					if _, err := first.ExecContext(
						ctx, tt.mutation,
					); err != nil {
						t.Fatal(err)
					}
				} else {
					if err := authorize(first); err != nil {
						t.Fatal(err)
					}
				}

				second := begin()
				defer second.Rollback()

				if _, err := second.ExecContext(
					ctx,
					"SET LOCAL lock_timeout = '350ms'",
				); err != nil {
					t.Fatal(err)
				}

				// The first transaction still holds its locks.
				// The competing transaction must be blocked.
				if revokeFirst {
					assertLockTimeout(authorize(second))
				} else {
					_, err := second.ExecContext(
						ctx, tt.mutation,
					)
					assertLockTimeout(err)
				}

				if err := second.Rollback(); err != nil {
					t.Fatal(err)
				}

				if err := first.Commit(); err != nil {
					t.Fatal(err)
				}

				// Retry the mutation after authorization
				// releases its locks.
				if !revokeFirst {
					mutation := begin()
					defer mutation.Rollback()

					if _, err := mutation.ExecContext(
						ctx, tt.mutation,
					); err != nil {
						t.Fatal(err)
					}

					if err := mutation.Commit(); err != nil {
						t.Fatal(err)
					}
				}

				// Fresh authorization must reject the
				// committed permission change.
				final := begin()
				defer final.Rollback()

				if err := authorize(final); !errors.Is(
					err, ErrForbidden,
				) {
					t.Fatalf(
						"expected revoked authorization, got %v",
						err,
					)
				}

				t.Log(
					"lock contention and committed revocation verified",
				)
			})
		}
	}
}
