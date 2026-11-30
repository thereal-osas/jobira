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

func TestIntegration_DisabledPlanPreservesPaidCompanyAccess(t *testing.T) {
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
	if err := adminDB.QueryRowContext(
		ctx, "SELECT current_database()",
	).Scan(&databaseName); err != nil {
		t.Fatal(err)
	}

	if databaseName != "jobira_test" {
		t.Fatalf("refusing to modify database %q", databaseName)
	}

	for _, planType := range []string{"duo", "small_team", "company"} {
		t.Run(planType, func(t *testing.T) {
			schema := fmt.Sprintf(
				"company_plan_deactivation_%d",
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

			_, err = db.ExecContext(ctx, `
                CREATE TABLE users (
                    id BIGINT PRIMARY KEY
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
                    is_active BOOLEAN NOT NULL DEFAULT TRUE
                );

                CREATE TABLE user_subscriptions (
                    id BIGINT PRIMARY KEY,
                    user_id BIGINT NOT NULL,
                    plan_id BIGINT NOT NULL,
                    status TEXT NOT NULL,
                    current_period_end TIMESTAMP NOT NULL,
                    cancel_at TIMESTAMP,
                    updated_at TIMESTAMP NOT NULL DEFAULT NOW()
                );
            `)
			if err != nil {
				t.Fatal(err)
			}

			_, err = db.ExecContext(ctx, `
    INSERT INTO users (id) VALUES (1)
`)
			if err != nil {
				t.Fatal(err)
			}

			_, err = db.ExecContext(ctx, `
    INSERT INTO companies (id, owner_id, account_type)
    VALUES (10, 1, $1)
`, planType)
			if err != nil {
				t.Fatal(err)
			}

			_, err = db.ExecContext(ctx, `
                INSERT INTO subscription_plans (
                    id, plan_type, cleaner_seat_limit, is_active
                ) VALUES (20, $1, 3, FALSE)
            `, planType)
			if err != nil {
				t.Fatal(err)
			}

			_, err = db.ExecContext(ctx, `
                INSERT INTO user_subscriptions (
                    id, user_id, plan_id, status, current_period_end
                ) VALUES (
                    30, 1, 20, 'active', (NOW() AT TIME ZONE 'UTC') + INTERVAL '30 days'
                )
            `)
			if err != nil {
				t.Fatal(err)
			}

			repo := NewSQLRepository(db)

			access, err := repo.GetCompanySubscriptionAccess(ctx, 10)
			if err != nil {
				t.Fatalf("paid subscriber lost access: %v", err)
			}

			if access.PlanType != planType {
				t.Fatalf("expected %q, got %q", planType, access.PlanType)
			}

			if access.CleanerSeatLimit != 3 {
				t.Fatalf("expected 3 seats, got %d", access.CleanerSeatLimit)
			}

			_, err = db.ExecContext(ctx, `
                UPDATE user_subscriptions
                SET current_period_end = (NOW() AT TIME ZONE 'UTC') - INTERVAL '1 day'
                WHERE id = 30
            `)
			if err != nil {
				t.Fatal(err)
			}

			access, err = repo.GetCompanySubscriptionAccess(ctx, 10)

			if access != nil {
				t.Fatalf("expired subscriber retained access: %+v", access)
			}

			if !errors.Is(err, ErrSeatPlanNotFound) {
				t.Fatalf("expected ErrSeatPlanNotFound, got %v", err)
			}
		})
	}
}
