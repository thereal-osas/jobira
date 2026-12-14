package billing

import (
	"context"
	"database/sql"
	"fmt"
	"net/url"
	"os"
	"testing"
	"time"

	_ "github.com/lib/pq"
	"github.com/stripe/stripe-go/v86"
)

func TestLiveRetirementCheckoutDiscovery(t *testing.T) {
	if os.Getenv("JOBIRA_LIVE_RETIREMENT_TEST") != "1" {
		t.Skip("live retirement test disabled")
	}

	dsn := os.Getenv("JOBIRA_TEST_DATABASE_URL")
	u, err := url.Parse(dsn)

	if err != nil || u == nil ||
		(u.Hostname() != "localhost" &&
			u.Hostname() != "127.0.0.1") ||
		u.Port() != "5433" ||
		u.Path != "/jobira_test" {
		t.Fatal("unsafe test database")
	}

	ctx, cancel := context.WithTimeout(
		context.Background(), 60*time.Second,
	)
	defer cancel()

	admin, err := sql.Open("postgres", dsn)
	if err != nil {
		t.Fatal(err)
	}
	defer admin.Close()

	var database string
	var version int
	var dirty bool

	err = admin.QueryRowContext(
		ctx, "SELECT current_database()",
	).Scan(&database)

	if err != nil || database != "jobira_test" {
		t.Fatal("unsafe database connection")
	}

	err = admin.QueryRowContext(
		ctx,
		"SELECT version, dirty FROM public.schema_migrations",
	).Scan(&version, &dirty)

	if err != nil || (version != 43 && version != 74 && version != 78) || dirty {
		t.Fatalf("unexpected migration: %d %v %v",
			version, dirty, err)
	}

	schema := fmt.Sprintf(
		"retirement_checkout_test_%d",
		time.Now().UnixNano(),
	)

	if _, err := admin.ExecContext(
		ctx, "CREATE SCHEMA "+schema,
	); err != nil {
		t.Fatal(err)
	}

	defer func() {
		cleanup, stop := context.WithTimeout(
			context.Background(), 10*time.Second,
		)
		defer stop()

		if _, err := admin.ExecContext(
			cleanup, "DROP SCHEMA "+schema+" CASCADE",
		); err != nil {
			t.Errorf("cleanup failed: %v", err)
		}
	}()

	q := u.Query()
	q.Set("search_path", schema)
	u.RawQuery = q.Encode()

	db, err := sql.Open("postgres", u.String())
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()

	var currentSchema string

	err = db.QueryRowContext(
		ctx, "SELECT current_schema()",
	).Scan(&currentSchema)

	if err != nil || currentSchema != schema {
		t.Fatal("unsafe fixture schema")
	}

	exec := func(query string, args ...any) {
		t.Helper()

		if _, err := db.ExecContext(
			ctx, query, args...,
		); err != nil {
			t.Fatal(err)
		}
	}

	exec(`CREATE TABLE subscription_plans (
        id BIGINT PRIMARY KEY,
        is_active BOOLEAN NOT NULL
    )`)

	exec(`CREATE TABLE billing_checkout_sessions (
        id BIGSERIAL PRIMARY KEY,
        user_id BIGINT NOT NULL,
        plan_id BIGINT NOT NULL,
        stripe_session_id TEXT NOT NULL UNIQUE,
        stripe_customer_id TEXT,
        stripe_subscription_id TEXT,
        status TEXT NOT NULL,
        created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
        updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
    )`)

	exec(`INSERT INTO subscription_plans
        (id, is_active)
        VALUES (1,FALSE),(2,TRUE),(3,FALSE)`)

	exec(`INSERT INTO billing_checkout_sessions
        (user_id, plan_id, stripe_session_id,
         stripe_customer_id, status)
        VALUES
        (101,1,'cs_retire_one','cus_one','created'),
        (102,1,'cs_retire_two','cus_two','created'),
        (103,1,'cs_completed','cus_three','completed'),
        (104,1,'cs_expired','cus_four','expired'),
        (105,2,'cs_active','cus_five','created'),
        (106,3,'cs_other_plan','cus_six','created')`)

	repo := NewSQLRepository(db)

	status := func(id string) string {
		t.Helper()

		var value string

		if err := db.QueryRowContext(
			ctx,
			`SELECT status FROM billing_checkout_sessions
             WHERE stripe_session_id = $1`,
			id,
		).Scan(&value); err != nil {
			t.Fatal(err)
		}

		return value
	}

	t.Run("disabled_plan_discovery", func(t *testing.T) {
		records, err := repo.listRetirementCheckouts(ctx, 1)

		if err != nil || len(records) != 2 {
			t.Fatalf("unexpected discovery: %+v %v",
				records, err)
		}

		if records[0].SessionID != "cs_retire_one" ||
			records[0].CustomerID != "cus_one" ||
			records[1].SessionID != "cs_retire_two" ||
			records[1].CustomerID != "cus_two" {
			t.Fatalf("incorrect checkout ownership: %+v",
				records)
		}
	})

	t.Run("active_plan_excluded", func(t *testing.T) {
		records, err := repo.listRetirementCheckouts(ctx, 2)

		if err != nil || len(records) != 0 {
			t.Fatal("active plan incorrectly selected")
		}
	})

	t.Run("other_plan_isolation", func(t *testing.T) {
		records, err := repo.listRetirementCheckouts(ctx, 3)

		if err != nil || len(records) != 1 ||
			records[0].SessionID != "cs_other_plan" {
			t.Fatal("cross-plan discovery failure")
		}
	})

	t.Run("unknown_plan", func(t *testing.T) {
		records, err := repo.listRetirementCheckouts(ctx, 999)

		if err != nil || len(records) != 0 {
			t.Fatal("unknown plan returned checkouts")
		}
	})

	t.Run("invalid_plan", func(t *testing.T) {
		if _, err := repo.listRetirementCheckouts(
			ctx, 0,
		); err == nil {
			t.Fatal("invalid plan accepted")
		}
	})

	t.Run("confirmed_expiration_persisted", func(t *testing.T) {
		exec(`UPDATE billing_checkout_sessions
              SET status = 'expired'
              WHERE stripe_session_id = 'cs_retire_two'`)

		client := &retirementCheckoutMock{
			retrieved: &stripe.CheckoutSession{
				ID: "cs_retire_one",
				Customer: &stripe.Customer{
					ID: "cus_one",
				},
				Mode:   stripe.CheckoutSessionMode("subscription"),
				Status: stripe.CheckoutSessionStatus("expired"),
			},
		}

		err := processRetirementCheckouts(
			ctx, repo, client, 1,
		)

		if err != nil {
			t.Fatal(err)
		}

		if status("cs_retire_one") != "expired" ||
			client.getCalls != 1 ||
			client.expireCalls != 0 {
			t.Fatal("confirmed expiration not persisted")
		}
	})

	t.Run("completed_checkout_preserved", func(t *testing.T) {
		if status("cs_completed") != "completed" {
			t.Fatal("completed checkout was modified")
		}
	})

	t.Run("active_plan_checkout_preserved", func(t *testing.T) {
		if status("cs_active") != "created" {
			t.Fatal("active checkout was modified")
		}
	})

	t.Run("other_plan_checkout_preserved", func(t *testing.T) {
		if status("cs_other_plan") != "created" {
			t.Fatal("unrelated checkout was modified")
		}
	})

	t.Run("repeat_processing_idempotent", func(t *testing.T) {
		client := &retirementCheckoutMock{}

		err := processRetirementCheckouts(
			ctx, repo, client, 1,
		)

		if err != nil || client.getCalls != 0 ||
			client.expireCalls != 0 {
			t.Fatal("expired checkout processed again")
		}
	})

	t.Run("completed_remote_checkout_preserved", func(t *testing.T) {
		exec(`UPDATE billing_checkout_sessions
              SET status = 'created'
              WHERE stripe_session_id = 'cs_retire_one'`)

		client := &retirementCheckoutMock{
			retrieved: &stripe.CheckoutSession{
				ID: "cs_retire_one",
				Customer: &stripe.Customer{
					ID: "cus_one",
				},
				Mode:   stripe.CheckoutSessionMode("subscription"),
				Status: stripe.CheckoutSessionStatus("complete"),
			},
		}

		err := processRetirementCheckouts(
			ctx, repo, client, 1,
		)

		if err == nil ||
			status("cs_retire_one") != "created" ||
			client.expireCalls != 0 {
			t.Fatal("completed checkout incorrectly expired")
		}
	})

	t.Run("reactivated_plan_excluded", func(t *testing.T) {
		exec(`UPDATE subscription_plans
              SET is_active = TRUE WHERE id = 1`)

		records, err := repo.listRetirementCheckouts(ctx, 1)

		if err != nil || len(records) != 0 {
			t.Fatal("reactivated plan incorrectly selected")
		}
	})
}
