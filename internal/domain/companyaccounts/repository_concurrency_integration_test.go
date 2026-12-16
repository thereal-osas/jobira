package companyaccounts

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"os"
	"sync"
	"testing"
	"time"

	"github.com/lib/pq"
)

func TestIntegration_NonDuoConcurrentSeatAllocation(t *testing.T) {
	dsn := os.Getenv("JOBIRA_TEST_DATABASE_URL")
	if dsn == "" {
		t.Skip("JOBIRA_TEST_DATABASE_URL not configured")
	}

	ctx := context.Background()

	adminDB, err := sql.Open("postgres", dsn)
	if err != nil {
		t.Fatal(err)
	}
	defer adminDB.Close()

	var databaseName string
	if err := adminDB.QueryRowContext(ctx,
		"SELECT current_database()",
	).Scan(&databaseName); err != nil {
		t.Fatal(err)
	}

	if databaseName != "jobira_test" {
		t.Fatalf("refusing to modify database %q", databaseName)
	}

	for _, planType := range []string{"small_team", "company"} {
		t.Run(planType, func(t *testing.T) {
			schema := fmt.Sprintf(
				"company_seat_test_%d",
				time.Now().UnixNano(),
			)

			_, err := adminDB.ExecContext(
				ctx,
				"CREATE SCHEMA "+pq.QuoteIdentifier(schema),
			)
			if err != nil {
				t.Fatal(err)
			}

			t.Cleanup(func() {
				_, dropErr := adminDB.ExecContext(
					context.Background(),
					"DROP SCHEMA IF EXISTS "+
						pq.QuoteIdentifier(schema)+" CASCADE",
				)
				if dropErr != nil {
					t.Errorf("schema cleanup: %v", dropErr)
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

			db.SetMaxOpenConns(10)

			_, err = db.ExecContext(ctx, `
                CREATE TABLE users (
                    id BIGINT PRIMARY KEY,
                        role TEXT NOT NULL DEFAULT 'company',
                        account_family TEXT NOT NULL DEFAULT 'company',
                        account_status TEXT NOT NULL DEFAULT 'active'
);

                CREATE TABLE companies (
                    id BIGINT PRIMARY KEY,
                    owner_id BIGINT NOT NULL,
                    account_type VARCHAR(30) NOT NULL
                );

                CREATE TABLE subscription_plans (
                    id BIGINT PRIMARY KEY,
                    plan_type TEXT NOT NULL,
                    cleaner_seat_limit INTEGER NOT NULL,
                    is_active BOOLEAN NOT NULL DEFAULT TRUE,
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
                    id BIGSERIAL PRIMARY KEY,
                    company_id BIGINT NOT NULL,
                    user_id BIGINT NOT NULL,
                    role TEXT NOT NULL,
                    status TEXT NOT NULL DEFAULT 'active',
                    created_at TIMESTAMP NOT NULL DEFAULT NOW(),
                    UNIQUE (company_id, user_id)
                );
            `)
			if err != nil {
				t.Fatal(err)
			}

			statements := []struct {
				query string
				args  []any
			}{
				{query: `INSERT INTO users (id) VALUES (1),(2),(3),(4),(5)`},
				{
					query: `INSERT INTO companies (id, owner_id, account_type)
                VALUES (10, 1, $1)`,
					args: []any{planType},
				},
				{
					query: `INSERT INTO subscription_plans
                (id, plan_type, cleaner_seat_limit, is_active)
                VALUES (20, $1, 3, TRUE)`,
					args: []any{planType},
				},
				{
					query: `INSERT INTO user_subscriptions
                (id, user_id, plan_id, status, current_period_end)
                VALUES (30, 1, 20, 'active', (NOW() AT TIME ZONE 'UTC') + INTERVAL '30 days')`,
				},
				{
					query: `INSERT INTO company_members
                (company_id, user_id, role, status)
                VALUES
                (10, 1, 'owner', 'active'),
                (10, 2, 'cleaner', 'active'),
                (10, 3, 'cleaner', 'active')`,
				},
			}

			for _, statement := range statements {
				if _, err := db.ExecContext(
					ctx, statement.query, statement.args...,
				); err != nil {
					t.Fatalf("test fixture setup failed: %v", err)
				}
			}
			repo := NewSQLRepository(db)

			start := make(chan struct{})
			results := make(chan error, 2)
			var wg sync.WaitGroup

			for _, userID := range []uint{4, 5} {
				wg.Add(1)

				go func(id uint) {
					defer wg.Done()
					<-start

					requestCtx, cancel := context.WithTimeout(
						context.Background(), 10*time.Second,
					)
					defer cancel()

					results <- repo.AddMember(
						requestCtx, 10, id, "cleaner",
					)
				}(userID)
			}

			close(start)
			wg.Wait()
			close(results)

			successes := 0
			rejected := 0

			for err := range results {
				switch {
				case err == nil:
					successes++
				case errors.Is(err, ErrSeatLimitReached):
					rejected++
				default:
					t.Fatalf("unexpected membership error: %v", err)
				}
			}

			var occupied int
			err = db.QueryRowContext(ctx, `
                SELECT COUNT(*)
                FROM company_members
                WHERE company_id = 10
                  AND role = 'cleaner'
                  AND status = 'active'
            `).Scan(&occupied)
			if err != nil {
				t.Fatal(err)
			}

			if successes != 1 || rejected != 1 || occupied != 3 {
				t.Fatalf(
					"expected 1 success, 1 rejection, 3 occupied; "+
						"got success=%d rejected=%d occupied=%d",
					successes, rejected, occupied,
				)
			}

			t.Logf(
				"%s concurrency passed: success=%d rejected=%d occupied=%d",
				planType, successes, rejected, occupied,
			)
		})
	}
}

func TestIntegration_NonDuoConcurrentSeatUpdates(t *testing.T) {
	dsn := os.Getenv("JOBIRA_TEST_DATABASE_URL")
	if dsn == "" {
		t.Skip("JOBIRA_TEST_DATABASE_URL not configured")
	}

	ctx := context.Background()

	adminDB, err := sql.Open("postgres", dsn)
	if err != nil {
		t.Fatal(err)
	}
	defer adminDB.Close()

	var databaseName string
	if err := adminDB.QueryRowContext(ctx,
		"SELECT current_database()",
	).Scan(&databaseName); err != nil {
		t.Fatal(err)
	}

	if databaseName != "jobira_test" {
		t.Fatalf("refusing to modify database %q", databaseName)
	}

	for _, planType := range []string{"small_team", "company"} {
		for _, operation := range []string{"reactivation", "promotion"} {
			t.Run(planType+"/"+operation, func(t *testing.T) {
				schema := fmt.Sprintf(
					"company_update_test_%d",
					time.Now().UnixNano(),
				)

				_, err := adminDB.ExecContext(
					ctx, "CREATE SCHEMA "+pq.QuoteIdentifier(schema),
				)
				if err != nil {
					t.Fatal(err)
				}

				t.Cleanup(func() {
					_, dropErr := adminDB.ExecContext(
						context.Background(),
						"DROP SCHEMA IF EXISTS "+
							pq.QuoteIdentifier(schema)+" CASCADE",
					)
					if dropErr != nil {
						t.Errorf("schema cleanup: %v", dropErr)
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
				db.SetMaxOpenConns(10)

				_, err = db.ExecContext(ctx, `
                    CREATE TABLE users (id BIGINT PRIMARY KEY,
                        role TEXT NOT NULL DEFAULT 'company',
                        account_family TEXT NOT NULL DEFAULT 'company',
                        account_status TEXT NOT NULL DEFAULT 'active'
);
                    CREATE TABLE companies (
                        id BIGINT PRIMARY KEY,
                        owner_id BIGINT NOT NULL,
                        account_type VARCHAR(30) NOT NULL
                    );
                    CREATE TABLE subscription_plans (
                        id BIGINT PRIMARY KEY,
                        plan_type TEXT NOT NULL,
                        cleaner_seat_limit INTEGER NOT NULL,
                        is_active BOOLEAN NOT NULL DEFAULT TRUE,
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
                        id BIGSERIAL PRIMARY KEY,
                        company_id BIGINT NOT NULL,
                        user_id BIGINT NOT NULL,
                        role TEXT NOT NULL,
                        status TEXT NOT NULL DEFAULT 'active',
                        created_at TIMESTAMP NOT NULL DEFAULT NOW(),
                        UNIQUE (company_id, user_id)
                    );
                `)
				if err != nil {
					t.Fatal(err)
				}

				seed := []struct {
					query string
					args  []any
				}{
					{query: `INSERT INTO users (id)
                            VALUES (1),(2),(3),(4),(5)`},
					{
						query: `INSERT INTO companies
                                (id, owner_id, account_type)
                                VALUES (10, 1, $1)`,
						args: []any{planType},
					},
					{
						query: `INSERT INTO subscription_plans
                                (id, plan_type, cleaner_seat_limit, is_active)
                                VALUES (20, $1, CASE WHEN $1 = 'company' AND $2 = 'promotion' THEN 4 ELSE 3 END, TRUE)`,
						args: []any{planType, operation},
					},
					{
						query: `INSERT INTO user_subscriptions
                                (id, user_id, plan_id, status, current_period_end)
                                VALUES
                                (30, 1, 20, 'active',
                                 (NOW() AT TIME ZONE 'UTC') + INTERVAL '30 days')`,
					},
					{
						query: `INSERT INTO company_members
                                (company_id, user_id, role, status)
                                VALUES
                                (10, 1, 'owner', 'active'),
                                (10, 2, 'cleaner', 'active'),
                                (10, 3, 'cleaner', 'active')`,
					},
				}

				for _, statement := range seed {
					if _, err := db.ExecContext(
						ctx, statement.query, statement.args...,
					); err != nil {
						t.Fatalf("fixture setup failed: %v", err)
					}
				}

				role := "cleaner"
				status := "inactive"
				if operation == "promotion" {
					role = "admin"
					status = "active"
				}

				for _, userID := range []uint{4, 5} {
					_, err := db.ExecContext(ctx, `
                        INSERT INTO company_members
                            (company_id, user_id, role, status)
                        VALUES (10, $1, $2, $3)
                    `, userID, role, status)
					if err != nil {
						t.Fatal(err)
					}
				}

				repo := NewSQLRepository(db)
				start := make(chan struct{})
				results := make(chan error, 2)
				var wg sync.WaitGroup

				for _, userID := range []uint{4, 5} {
					wg.Add(1)
					go func(id uint) {
						defer wg.Done()
						<-start

						requestCtx, cancel := context.WithTimeout(
							context.Background(), 10*time.Second,
						)
						defer cancel()

						var updateErr error
						if operation == "reactivation" {
							updateErr = repo.UpdateMemberStatus(
								requestCtx, 10, id, "active",
							)
						} else {
							updateErr = repo.UpdateMemberRole(
								requestCtx, 10, id, "cleaner",
							)
						}
						results <- updateErr
					}(userID)
				}

				close(start)
				wg.Wait()
				close(results)

				successes := 0
				rejected := 0

				for err := range results {
					switch {
					case err == nil:
						successes++
					case errors.Is(err, ErrSeatLimitReached):
						rejected++
					default:
						t.Fatalf("unexpected update error: %v", err)
					}
				}

				var occupied int
				err = db.QueryRowContext(ctx, `
                    SELECT COUNT(*)
                    FROM company_members
                    WHERE company_id = 10
                      AND (role = 'cleaner' OR ($1 = 'company' AND role = 'admin'))
                      AND status = 'active'
                `, planType).Scan(&occupied)
				if err != nil {
					t.Fatal(err)
				}

				expectedSuccesses := 1
				expectedRejected := 1
				expectedOccupied := 3

				if planType == "company" && operation == "promotion" {
					// Active administrators already consume company seats.
					// Changing their role must not consume additional capacity.
					expectedSuccesses = 2
					expectedRejected = 0
					expectedOccupied = 4
				}

				if successes != expectedSuccesses ||
					rejected != expectedRejected ||
					occupied != expectedOccupied {
					t.Fatalf(
						"expected success=%d rejected=%d occupied=%d; got success=%d rejected=%d occupied=%d",
						expectedSuccesses, expectedRejected, expectedOccupied,
						successes, rejected, occupied,
					)
				}

				t.Logf(
					"%s %s passed: success=%d rejected=%d occupied=%d",
					planType, operation, successes, rejected, occupied,
				)
			})
		}
	}
}
