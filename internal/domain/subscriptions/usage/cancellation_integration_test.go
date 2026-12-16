package usage

import (
	"context"
	"database/sql"
	"fmt"
	"net/url"
	"os"
	"testing"
	"time"

	"github.com/lib/pq"
)

func TestIntegration_UsageCancellationLifecycle(t *testing.T) {
	dsn := os.Getenv("JOBIRA_TEST_DATABASE_URL")
	if dsn == "" {
		t.Skip("JOBIRA_TEST_DATABASE_URL not configured")
	}

	parsed, err := url.Parse(dsn)
	if err != nil ||
		(parsed.Hostname() != "localhost" &&
			parsed.Hostname() != "127.0.0.1") ||
		parsed.Port() != "5433" ||
		(parsed.Path != "/jobira_test" &&
			parsed.Path != "/jobira_talent_test_20261212182541") {
		t.Fatal("unsafe test database target")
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

	if databaseName != "jobira_test" &&
		databaseName != "jobira_talent_test_20261212182541" {
		t.Fatal("unexpected database")
	}

	var version int
	var dirty bool

	if err := adminDB.QueryRowContext(ctx,
		"SELECT version, dirty FROM schema_migrations",
	).Scan(&version, &dirty); err != nil {
		t.Fatal(err)
	}

	if version < 77 || dirty {
		t.Fatalf("unexpected migration state: %d/%v", version, dirty)
	}

	schema := fmt.Sprintf("usage_cancel_test_%d", time.Now().UnixNano())
	quoted := pq.QuoteIdentifier(schema)

	if _, err := adminDB.ExecContext(
		ctx, "CREATE SCHEMA "+quoted,
	); err != nil {
		t.Fatal(err)
	}

	defer func() {
		cleanupCtx, cleanupCancel := context.WithTimeout(
			context.Background(), 10*time.Second,
		)
		defer cleanupCancel()

		if _, err := adminDB.ExecContext(cleanupCtx,
			"DROP SCHEMA IF EXISTS "+quoted+" CASCADE",
		); err != nil {
			t.Errorf("schema cleanup: %v", err)
		}
	}()

	testDSN, err := pq.ParseURL(dsn)
	if err != nil {
		t.Fatal(err)
	}

	db, err := sql.Open("postgres", testDSN+" search_path="+schema)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()

	exec := func(query string, args ...interface{}) {
		t.Helper()
		if _, err := db.ExecContext(ctx, query, args...); err != nil {
			t.Fatal(err)
		}
	}

	exec(`
        CREATE TABLE subscription_plans (
            id BIGINT PRIMARY KEY,
            is_active BOOLEAN NOT NULL,
            role_type TEXT NOT NULL,
            plan_type TEXT NOT NULL,
            application_limit INTEGER,
            job_post_limit INTEGER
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

	repo := NewSQLRepository(db)

	families := []struct {
		role string
		plan string
	}{
		{"cleaner", "solo"},
		{"cleaner", "duo"},
		{"cleaner", "small_team"},
		{"company", "company"},
		{"recruiter", "recruiter"},
		{"client", "household"},
	}

	for i, family := range families {
		id := uint(i + 1)

		exec(`
            INSERT INTO subscription_plans
            VALUES ($1, TRUE, $2, $3, 20, 10)
        `, id, family.role, family.plan)

		exec(`
            INSERT INTO user_subscriptions
                (id, user_id, plan_id, status, current_period_end)
            VALUES ($1, $1, $1, 'active',
                (NOW() AT TIME ZONE 'UTC') + INTERVAL '30 days')
        `, id)

		for _, state := range []struct {
			name     string
			deadline string
			expected string
		}{
			{"future", "(NOW() AT TIME ZONE 'UTC') + INTERVAL '1 day'", "active"},
			{"reached", "(NOW() AT TIME ZONE 'UTC')", "expired"},
			{"past", "(NOW() AT TIME ZONE 'UTC') - INTERVAL '1 day'", "expired"},
			{"resumed", "NULL", "active"},
		} {
			t.Run(family.plan+"/"+state.name, func(t *testing.T) {
				exec("UPDATE user_subscriptions SET cancel_at = "+
					state.deadline+" WHERE user_id = $1", id)

				access, err := repo.GetUserSubscriptionAccess(ctx, id)
				if err != nil || access == nil {
					t.Fatalf("subscription lookup failed: %v", err)
				}

				if access.Status != state.expected {
					t.Fatalf("expected %s, got %s",
						state.expected, access.Status)
				}

				expectedApplications := 0
				if family.role == "cleaner" || family.role == "company" {
					expectedApplications = 20
				}

				if int(access.ApplicationLimit) != expectedApplications ||
					int(access.JobPostLimit) != 10 {
					t.Fatal("subscription plan limits changed")
				}
			})
		}
	}
}
