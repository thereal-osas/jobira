package usage

import (
	"context"
	"database/sql"
	"fmt"
	"os"
	"testing"
	"time"

	"github.com/lib/pq"
)

func TestIntegration_UsageDisabledPlanLifecycle(t *testing.T) {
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

	if databaseName != "jobira_test" &&
		databaseName != "jobira_talent_test_20261212182541" {
		t.Fatalf("unsafe database: %s", databaseName)
	}

	schema := fmt.Sprintf(
		"usage_plan_deactivation_%d",
		time.Now().UnixNano(),
	)

	_, err = adminDB.ExecContext(
		ctx,
		"CREATE SCHEMA "+pq.QuoteIdentifier(schema),
	)
	if err != nil {
		t.Fatal(err)
	}

	defer func() {
		_, err := adminDB.ExecContext(
			context.Background(),
			"DROP SCHEMA "+
				pq.QuoteIdentifier(schema)+" CASCADE",
		)
		if err != nil {
			t.Errorf("schema cleanup failed: %v", err)
		}
	}()

	testDSN, err := pq.ParseURL(dsn)
	if err != nil {
		testDSN = dsn
	}

	db, err := sql.Open(
		"postgres",
		testDSN+" search_path="+schema,
	)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()

	_, err = db.ExecContext(ctx, `
        CREATE TABLE subscription_plans (
            id BIGINT PRIMARY KEY,
            role_type TEXT NOT NULL,
            plan_type TEXT NOT NULL,
            is_active BOOLEAN NOT NULL,
            application_limit INTEGER NOT NULL,
            job_post_limit INTEGER NOT NULL
        );

        CREATE TABLE user_subscriptions (
            id BIGINT PRIMARY KEY,
            user_id BIGINT NOT NULL UNIQUE,
            plan_id BIGINT NOT NULL,
            status TEXT NOT NULL,
            current_period_end TIMESTAMP,
            trial_started_at TIMESTAMP,
            trial_ends_at TIMESTAMP,
            cancel_at TIMESTAMP
        );
    `)
	if err != nil {
		t.Fatal(err)
	}

	repo := NewSQLRepository(db)

	families := []struct {
		name string
		role string
	}{
		{"solo", "cleaner"},
		{"duo", "cleaner"},
		{"small_team", "cleaner"},
		{"company", "company"},
		{"recruiter", "recruiter"},
		{"household", "client"},
	}

	now := time.Now().UTC().Truncate(time.Second)
	future := now.Add(24 * time.Hour)
	past := now.Add(-24 * time.Hour)

	scenarios := []struct {
		name      string
		status    string
		periodEnd *time.Time
		cancelAt  *time.Time
		expected  string
	}{
		{"paid_period_valid", "active", &future, nil, "active"},
		{"future_cancellation", "active", &future, &future, "active"},
		{"expired_period", "active", &past, nil, "expired"},
		{"elapsed_cancellation", "active", &future, &past, "expired"},
		{"missing_period", "active", nil, nil, "expired"},
		{"failed_payment", "past_due", &future, nil, "ineligible"},
		{"terminal_cancellation", "cancelled", &future, nil, "ineligible"},
	}

	for i, family := range families {
		id := i + 1

		_, err := db.ExecContext(ctx, `
            INSERT INTO subscription_plans (
                id, role_type, plan_type, is_active,
                application_limit, job_post_limit
            ) VALUES ($1, $2, $3, FALSE, 20, 10)
        `, id, family.role, family.name)
		if err != nil {
			t.Fatal(err)
		}

		_, err = db.ExecContext(ctx, `
            INSERT INTO user_subscriptions (
                id, user_id, plan_id, status,
                current_period_end
            ) VALUES ($1, $1, $1, 'active', $2)
        `, id, future)
		if err != nil {
			t.Fatal(err)
		}

		for _, scenario := range scenarios {
			t.Run(family.name+"/"+scenario.name, func(t *testing.T) {
				_, err := db.ExecContext(ctx, `
                    UPDATE user_subscriptions
                    SET status = $1,
                        current_period_end = $2,
                        cancel_at = $3
                    WHERE user_id = $4
                `,
					scenario.status,
					scenario.periodEnd,
					scenario.cancelAt,
					id,
				)
				if err != nil {
					t.Fatal(err)
				}

				access, err := repo.GetUserSubscriptionAccess(
					ctx, uint(id),
				)
				if err != nil {
					t.Fatal(err)
				}

				if access == nil {
					t.Fatal("missing subscription access")
				}

				if access.Status != scenario.expected {
					t.Fatalf(
						"status=%q expected=%q",
						access.Status,
						scenario.expected,
					)
				}

				if scenario.expected == "active" {
					expectedApplications := 0

					if family.role == "cleaner" ||
						family.role == "company" {
						expectedApplications = 20
					}

					if int(access.ApplicationLimit) != expectedApplications {
						t.Fatalf(
							"application limit=%v expected=%d",
							access.ApplicationLimit,
							expectedApplications,
						)
					}

					if int(access.JobPostLimit) != 10 {
						t.Fatalf(
							"job post limit=%v expected=10",
							access.JobPostLimit,
						)
					}
				}

				var enabled bool

				err = db.QueryRowContext(ctx, `
                    SELECT is_active
                    FROM subscription_plans
                    WHERE id = $1
                `, id).Scan(&enabled)

				if err != nil {
					t.Fatal(err)
				}

				if enabled {
					t.Fatal("disabled plan was unexpectedly re-enabled")
				}
			})
		}
	}
}
