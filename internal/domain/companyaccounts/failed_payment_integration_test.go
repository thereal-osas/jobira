package companyaccounts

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

func TestIntegration_FailedPaymentCompanyRestrictions(t *testing.T) {
	dsn := os.Getenv("JOBIRA_TEST_DATABASE_URL")
	if dsn == "" {
		t.Skip("JOBIRA_TEST_DATABASE_URL not configured")
	}

	ctx, cancel := context.WithTimeout(
		context.Background(), 60*time.Second,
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

	var version int
	var dirty bool

	if err := adminDB.QueryRowContext(
		ctx, "SELECT version, dirty FROM schema_migrations",
	).Scan(&version, &dirty); err != nil {
		t.Fatal(err)
	}

	if version < 74 || version > 76 || dirty {
		t.Fatalf("unexpected migration state: %d/%v", version, dirty)
	}

	for _, family := range []string{
		"duo", "small_team", "company",
	} {
		for _, status := range []string{
			"past_due", "unpaid", "incomplete_expired", "scheduled_cancellation",
		} {
			t.Run(family+"/"+status, func(t *testing.T) {
				schema := fmt.Sprintf(
					"company_failed_payment_%d",
					time.Now().UnixNano(),
				)

				quoted := pq.QuoteIdentifier(schema)

				if _, err := adminDB.ExecContext(
					ctx, "CREATE SCHEMA "+quoted,
				); err != nil {
					t.Fatal(err)
				}

				t.Cleanup(func() {
					cleanupCtx, cleanupCancel := context.WithTimeout(
						context.Background(), 10*time.Second,
					)
					defer cleanupCancel()

					if _, err := adminDB.ExecContext(
						cleanupCtx,
						"DROP SCHEMA IF EXISTS "+quoted+" CASCADE",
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

				exec := func(query string, args ...interface{}) {
					t.Helper()

					if _, err := db.ExecContext(
						ctx, query, args...,
					); err != nil {
						t.Fatal(err)
					}
				}

				exec(`
                    CREATE TABLE users (
                        id BIGINT PRIMARY KEY,
                        role TEXT NOT NULL DEFAULT 'company',
                        account_family TEXT NOT NULL DEFAULT 'company',
                        account_status TEXT NOT NULL DEFAULT 'active'
);

                    CREATE TABLE companies (
                        id BIGINT PRIMARY KEY,
                        owner_id BIGINT NOT NULL,
                        account_type TEXT NOT NULL
                    );

                    CREATE TABLE subscription_plans (
                        id BIGINT PRIMARY KEY,
                        plan_type TEXT NOT NULL,
                        cleaner_seat_limit INTEGER NOT NULL,
                        is_active BOOLEAN NOT NULL,
                        role_type TEXT NOT NULL DEFAULT 'company',
                        subscription_tier TEXT NOT NULL DEFAULT 'standard',
                        billing_interval TEXT NOT NULL DEFAULT 'monthly',
                        included_permanent_seats INTEGER
                            GENERATED ALWAYS AS (cleaner_seat_limit) STORED
);

                    CREATE TABLE user_subscriptions (
                        id BIGINT PRIMARY KEY,
                        user_id BIGINT NOT NULL,
                        plan_id BIGINT NOT NULL,
                        status TEXT NOT NULL,
                        current_period_end TIMESTAMP NOT NULL,
                        cancel_at TIMESTAMP,
                        updated_at TIMESTAMP NOT NULL DEFAULT NOW(),
                        stripe_subscription_id TEXT
);
                    CREATE TABLE company_paid_seat_entitlements (
                        user_id BIGINT NOT NULL,
                        plan_id BIGINT NOT NULL,
                        stripe_subscription_id TEXT NOT NULL,
                        stripe_price_id TEXT NOT NULL,
                        billing_interval TEXT NOT NULL,
                        paid_period_end TIMESTAMPTZ NOT NULL,
                        quantity INTEGER NOT NULL
                    );

                    CREATE TABLE company_seat_prices (
                        billing_interval TEXT NOT NULL,
                        stripe_price_id TEXT NOT NULL
                    );

                    CREATE TABLE platform_access_settings (
                        id BIGINT PRIMARY KEY,
                        launch_grace_enabled BOOLEAN NOT NULL DEFAULT FALSE,
                        launch_grace_started_at TIMESTAMP,
                        updated_at TIMESTAMP NOT NULL DEFAULT NOW()
                    );


                    CREATE TABLE company_members (
                        id BIGINT GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
                        company_id BIGINT NOT NULL,
                        user_id BIGINT NOT NULL,
                        role TEXT NOT NULL,
                        status TEXT NOT NULL,
                        created_at TIMESTAMP NOT NULL DEFAULT NOW(),
                        UNIQUE(company_id, user_id)
                    );
                `)

				exec(`INSERT INTO users VALUES (1), (2), (3)`)

				exec(`
                    INSERT INTO companies
                    VALUES (10, 1, $1)
                `, family)

				exec(`
                    INSERT INTO subscription_plans
                    VALUES (20, $1, 3, TRUE)
                `, family)

				exec(`
                    INSERT INTO user_subscriptions (
                        id, user_id, plan_id, status,
                        current_period_end
                    ) VALUES (
                        30, 1, 20, 'active',
                        (NOW() AT TIME ZONE 'UTC') + INTERVAL '30 days'
                    )
                `)

				exec(`
                    INSERT INTO company_members (
                        company_id, user_id, role, status
                    ) VALUES
                        (10, 1, 'owner', 'active'),
                        (10, 2, 'cleaner', 'inactive')
                `)

				repo := NewSQLRepository(db)

				access, err := repo.GetCompanySubscriptionAccess(ctx, 10)
				if err != nil || access == nil {
					t.Fatalf("active positive control failed: %v", err)
				}

				if access.PlanType != family ||
					access.CleanerSeatLimit != 3 {
					t.Fatalf("incorrect active access: %+v", access)
				}

				if status == "scheduled_cancellation" {
					exec(`
        UPDATE user_subscriptions
        SET cancel_at = (NOW() AT TIME ZONE 'UTC') + INTERVAL '1 day'
        WHERE id = 30
    `)

					access, err = repo.GetCompanySubscriptionAccess(ctx, 10)
					if err != nil || access == nil || access.PlanType != family {
						t.Fatalf("future cancellation removed paid access: %v", err)
					}

					limit, err := repo.GetCleanerSeatLimit(ctx, 10)
					if err != nil || limit != 3 {
						t.Fatalf("future cancellation removed seats: %d/%v", limit, err)
					}

					exec(`
        UPDATE user_subscriptions
        SET cancel_at = (NOW() AT TIME ZONE 'UTC') - INTERVAL '1 second'
        WHERE id = 30
    `)
				} else {
					exec(`
        UPDATE user_subscriptions
        SET status = $1
        WHERE id = 30
    `, status)
				}

				assertDenied := func(name string, err error) {
					t.Helper()

					if !errors.Is(err, ErrSeatPlanNotFound) {
						t.Fatalf("%s: expected seat plan denial, got %v",
							name, err)
					}
				}

				access, err = repo.GetCompanySubscriptionAccess(ctx, 10)
				assertDenied("subscription access", err)

				if access != nil {
					t.Fatal("failed subscription returned access")
				}

				limit, err := repo.GetCleanerSeatLimit(ctx, 10)
				assertDenied("seat limit", err)

				if limit != 0 {
					t.Fatalf("failed subscription returned %d seats", limit)
				}

				assertDenied(
					"add cleaner",
					repo.AddMember(ctx, 10, 3, "cleaner"),
				)

				assertDenied(
					"reactivate cleaner",
					repo.UpdateMemberStatus(ctx, 10, 2, "active"),
				)

				assertDenied(
					"change member role",
					repo.UpdateMemberRole(ctx, 10, 2, "cleaner"),
				)

				if family != "duo" {
					assertDenied(
						"add administrator",
						repo.AddMember(ctx, 10, 3, "admin"),
					)

					assertDenied(
						"promote administrator",
						repo.UpdateMemberRole(ctx, 10, 2, "admin"),
					)
				}

				var members int

				if err := db.QueryRowContext(
					ctx,
					"SELECT COUNT(*) FROM company_members WHERE company_id = 10",
				).Scan(&members); err != nil {
					t.Fatal(err)
				}

				if members != 2 {
					t.Fatalf("membership records changed: %d", members)
				}

				var role, memberStatus string

				if err := db.QueryRowContext(
					ctx,
					`SELECT role, status FROM company_members
                     WHERE company_id = 10 AND user_id = 2`,
				).Scan(&role, &memberStatus); err != nil {
					t.Fatal(err)
				}

				if role != "cleaner" || memberStatus != "inactive" {
					t.Fatal("denied request modified membership")
				}

				exec(`
                    UPDATE user_subscriptions
                    SET status = 'active', cancel_at = NULL
                    WHERE id = 30
                `)

				if err := repo.UpdateMemberStatus(
					ctx, 10, 2, "active",
				); err != nil {
					t.Fatalf("restored subscription could not reactivate: %v", err)
				}

				if err := repo.AddMember(
					ctx, 10, 3, "cleaner",
				); err != nil {
					t.Fatalf("restored subscription could not add member: %v", err)
				}

				if err := db.QueryRowContext(
					ctx,
					`SELECT COUNT(*) FROM company_members
                     WHERE company_id = 10 AND status = 'active'`,
				).Scan(&members); err != nil {
					t.Fatal(err)
				}

				if members != 3 {
					t.Fatalf("expected 3 active members, got %d", members)
				}
			})
		}
	}
}
