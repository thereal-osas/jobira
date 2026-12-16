package subscriptionaccess

import (
	"context"
	"database/sql"
	"net/url"
	"os"
	"testing"
	"time"

	_ "github.com/lib/pq"
)

func TestLiveRepeatBookingPromotionalEntitlement(t *testing.T) {
	dsn := os.Getenv("JOBIRA_REPEAT_PROMOTION_TEST_DATABASE_URL")
	if dsn == "" {
		t.Skip("isolated repeat promotion database not configured")
	}

	parsed, err := url.Parse(dsn)
	if err != nil {
		t.Fatal(err)
	}

	if (parsed.Hostname() != "localhost" &&
		parsed.Hostname() != "127.0.0.1") ||
		parsed.Port() != "5433" ||
		parsed.Path != "/jobira_talent_test_20261212182541" {
		t.Fatal("unsafe repeat promotion database")
	}

	db, err := sql.Open("postgres", dsn)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()

	ctx, cancel := context.WithTimeout(
		context.Background(), 60*time.Second,
	)
	defer cancel()

	var name string
	var port, version int
	var dirty bool

	err = db.QueryRowContext(ctx, `
        SELECT current_database(),
               inet_server_port(),
               version,
               dirty
        FROM public.schema_migrations
    `).Scan(&name, &port, &version, &dirty)

	if err != nil ||
		name != "jobira_talent_test_20261212182541" ||
		port != 5433 || version != 78 || dirty {
		t.Fatalf("unsafe database state: %v", err)
	}

	cases := []struct {
		name          string
		enabled       bool
		ageDays       int
		planActive    bool
		planFamily    string
		accountStatus string
		expected      bool
	}{
		{"active_promotion", true, 5, true,
			"household", "active", true},
		{"disabled_promotion", false, 5, true,
			"household", "active", false},
		{"expired_promotion", true, 150, true,
			"household", "active", false},
		{"disabled_standard_plan", true, 5, false,
			"household", "active", false},
		{"mismatched_plan_family", true, 5, true,
			"business_client", "active", false},
		{"suspended_account", true, 5, true,
			"household", "suspended", false},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			tx, err := db.BeginTx(ctx, nil)
			if err != nil {
				t.Fatal(err)
			}
			defer tx.Rollback()

			exec := func(query string, args ...any) {
				t.Helper()
				if _, err := tx.ExecContext(
					ctx, query, args...,
				); err != nil {
					t.Fatal(err)
				}
			}

			exec(`CREATE TEMP TABLE users AS
                SELECT * FROM public.users WITH NO DATA`)

			exec(`CREATE TEMP TABLE subscription_plans AS
                SELECT * FROM public.subscription_plans
                WITH NO DATA`)

			exec(`CREATE TEMP TABLE user_subscriptions AS
                SELECT * FROM public.user_subscriptions
                WITH NO DATA`)

			exec(`CREATE TEMP TABLE platform_access_settings AS
                SELECT * FROM public.platform_access_settings
                WITH NO DATA`)

			exec(`SET LOCAL search_path = pg_temp, pg_catalog`)

			exec(`
                INSERT INTO users (
                    id, role, account_family, account_status
                )
                VALUES (1,'client','household',$1)
            `, tc.accountStatus)

			exec(`
                INSERT INTO subscription_plans (
                    id, role_type, plan_type,
                    subscription_tier, billing_interval,
                    is_active, posting_included, job_post_limit
                )
                VALUES (
                    1,'client',$1,'standard',
                    'monthly',$2,TRUE,100
                )
            `, tc.planFamily, tc.planActive)

			exec(`
                INSERT INTO platform_access_settings (
                    id, launch_grace_enabled,
                    launch_grace_started_at,
                    launch_grace_days
                )
                VALUES (
                    1,$1,
                    (NOW() AT TIME ZONE 'UTC')
                    - ($2::int * INTERVAL '1 day'),
                    60
                )
            `, tc.enabled, tc.ageDays)

			allowed, err := CanUseRepeatBookingInTransaction(
				ctx, tx, 1,
			)

			if err != nil {
				t.Fatal(err)
			}

			if allowed != tc.expected {
				t.Fatalf(
					"expected entitlement %v, received %v",
					tc.expected, allowed,
				)
			}

			if err := tx.Rollback(); err != nil {
				t.Fatal(err)
			}
		})
	}
}
