package billing

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"io/fs"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	_ "github.com/lib/pq"
)

func TestLiveCheckoutPurchaseEvidence(t *testing.T) {
	if os.Getenv("JOBIRA_LIVE_RETIREMENT_TEST") != "1" {
		t.Skip("live retirement tests not enabled")
	}

	raw := os.Getenv("JOBIRA_TEST_DATABASE_URL")

	u, err := url.Parse(raw)
	if err != nil ||
		u == nil ||
		(u.Scheme != "postgres" && u.Scheme != "postgresql") ||
		(u.Hostname() != "localhost" &&
			u.Hostname() != "127.0.0.1") ||
		u.Port() != "5433" ||
		u.Path != "/jobira_test" {
		t.Fatal("unsafe integration database")
	}

	ctx, cancel := context.WithTimeout(
		context.Background(), 120*time.Second,
	)
	defer cancel()

	admin, err := sql.Open("postgres", raw)
	if err != nil {
		t.Fatal(err)
	}
	defer admin.Close()

	var database string
	var version int
	var dirty bool

	if err := admin.QueryRowContext(
		ctx, "SELECT current_database()",
	).Scan(&database); err != nil {
		t.Fatal(err)
	}

	if database != "jobira_test" {
		t.Fatal("incorrect database")
	}

	if err := admin.QueryRowContext(
		ctx,
		"SELECT version, dirty FROM public.schema_migrations",
	).Scan(&version, &dirty); err != nil {
		t.Fatal(err)
	}

	if (version != 43 && version != 74 && version != 78) || dirty {
		t.Fatal("expected clean migration 43, 74 or 78")
	}

	schema := fmt.Sprintf(
		"purchase_evidence_live_%d",
		time.Now().UnixNano(),
	)

	if _, err := admin.ExecContext(
		ctx, "CREATE SCHEMA "+schema,
	); err != nil {
		t.Fatal(err)
	}

	defer func() {
		cleanup, stop := context.WithTimeout(
			context.Background(), 15*time.Second,
		)
		defer stop()

		if _, err := admin.ExecContext(
			cleanup, "DROP SCHEMA "+schema+" CASCADE",
		); err != nil {
			t.Errorf("schema cleanup failed: %v", err)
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

	if err := db.QueryRowContext(
		ctx, "SELECT current_schema()",
	).Scan(&currentSchema); err != nil {
		t.Fatal(err)
	}

	if currentSchema != schema {
		t.Fatal("isolated schema not selected")
	}

	exec := func(t *testing.T, query string, args ...interface{}) {
		t.Helper()

		if _, err := db.ExecContext(
			ctx, query, args...,
		); err != nil {
			t.Fatal(err)
		}
	}

	exec(t, `
        CREATE TABLE subscription_plans (
            id BIGINT PRIMARY KEY,
            is_active BOOLEAN NOT NULL DEFAULT TRUE,
            stripe_price_id TEXT
        );

        CREATE TABLE billing_checkout_sessions (
            id BIGSERIAL PRIMARY KEY,
            user_id BIGINT NOT NULL,
            plan_id BIGINT NOT NULL,
            stripe_session_id TEXT NOT NULL UNIQUE,
            stripe_customer_id TEXT,
            stripe_subscription_id TEXT,
            status TEXT NOT NULL DEFAULT 'created',
            created_at TIMESTAMP NOT NULL DEFAULT NOW(),
            updated_at TIMESTAMP NOT NULL DEFAULT NOW()
        );

        INSERT INTO subscription_plans
            (id, is_active, stripe_price_id)
        VALUES
            (1, TRUE, 'price_original'),
            (2, TRUE, 'price_other');

        INSERT INTO billing_checkout_sessions (
            user_id, plan_id, stripe_session_id,
            stripe_customer_id
        )
        VALUES (10, 1, 'cs_legacy', 'cus_legacy');
    `)

	var migrations []string

	err = filepath.WalkDir(
		"../../..",
		func(path string, entry fs.DirEntry, err error) error {
			if err != nil {
				return err
			}

			if !entry.IsDir() &&
				entry.Name() == "000044_subscription_plan_retirement.up.sql" {
				migrations = append(migrations, path)
			}

			return nil
		},
	)

	if err != nil {
		t.Fatal(err)
	}

	if len(migrations) != 1 {
		t.Fatalf("expected one migration, got %d", len(migrations))
	}

	migration, err := os.ReadFile(migrations[0])
	if err != nil {
		t.Fatal(err)
	}

	exec(t, string(migration))

	repo := NewSQLRepository(db)

	record := &CheckoutSessionRecord{
		UserID:                20,
		PlanID:                1,
		StripeSessionID:       "cs_purchase",
		StripeCustomerID:      "cus_purchase",
		PurchaseStripePriceID: "price_original",
		Status:                "created",
	}

	assertPrice := func(t *testing.T, expected string) {
		t.Helper()

		price, err := repo.GetCheckoutPurchasePrice(ctx, record)
		if err != nil {
			t.Fatal(err)
		}

		if price != expected {
			t.Fatalf("expected %q, got %q", expected, price)
		}
	}

	rejectUpdate := func(t *testing.T, query string) {
		t.Helper()

		_, err := db.ExecContext(ctx, query)
		if err == nil {
			t.Fatal("unsafe mutation accepted")
		}

		if !strings.Contains(err.Error(), "immutable") {
			t.Fatalf("unexpected rejection: %v", err)
		}

		assertPrice(t, "price_original")
	}

	t.Run("legacy_evidence_remains_unknown", func(t *testing.T) {
		legacy := &CheckoutSessionRecord{
			UserID:           10,
			PlanID:           1,
			StripeSessionID:  "cs_legacy",
			StripeCustomerID: "cus_legacy",
		}

		price, err := repo.GetCheckoutPurchasePrice(ctx, legacy)
		if err != nil || price != "" {
			t.Fatalf("unexpected legacy evidence: %q %v", price, err)
		}
	})

	t.Run("actual_repository_persistence", func(t *testing.T) {
		if err := repo.SaveCheckoutSession(ctx, record); err != nil {
			t.Fatal(err)
		}

		if record.ID == 0 ||
			record.CreatedAt.IsZero() ||
			record.UpdatedAt.IsZero() {
			t.Fatal("incomplete persisted checkout")
		}

		assertPrice(t, "price_original")
	})

	t.Run("duplicate_checkout_rejected", func(t *testing.T) {
		duplicate := *record
		duplicate.PurchaseStripePriceID = "price_other"

		if err := repo.SaveCheckoutSession(ctx, &duplicate); err == nil {
			t.Fatal("duplicate checkout accepted")
		}

		assertPrice(t, "price_original")
	})

	t.Run("plan_price_change_preserves_purchase", func(t *testing.T) {
		exec(t, `
            UPDATE subscription_plans
            SET stripe_price_id = 'price_replacement'
            WHERE id = 1
        `)

		assertPrice(t, "price_original")
	})

	t.Run("incorrect_owner_rejected", func(t *testing.T) {
		wrong := *record
		wrong.UserID = 999

		_, err := repo.GetCheckoutPurchasePrice(ctx, &wrong)

		if !errors.Is(err, ErrCheckoutSessionNotFound) {
			t.Fatalf("unexpected error: %v", err)
		}
	})

	t.Run("incorrect_plan_rejected", func(t *testing.T) {
		wrong := *record
		wrong.PlanID = 2

		_, err := repo.GetCheckoutPurchasePrice(ctx, &wrong)

		if !errors.Is(err, ErrCheckoutSessionNotFound) {
			t.Fatalf("unexpected error: %v", err)
		}
	})

	t.Run("incorrect_customer_rejected", func(t *testing.T) {
		wrong := *record
		wrong.StripeCustomerID = "cus_other"

		_, err := repo.GetCheckoutPurchasePrice(ctx, &wrong)

		if !errors.Is(err, ErrCheckoutSessionNotFound) {
			t.Fatalf("unexpected error: %v", err)
		}
	})

	t.Run("incorrect_session_rejected", func(t *testing.T) {
		wrong := *record
		wrong.StripeSessionID = "cs_other"

		_, err := repo.GetCheckoutPurchasePrice(ctx, &wrong)

		if !errors.Is(err, ErrCheckoutSessionNotFound) {
			t.Fatalf("unexpected error: %v", err)
		}
	})

	t.Run("price_overwrite_rejected", func(t *testing.T) {
		rejectUpdate(t, `
            UPDATE billing_checkout_sessions
            SET purchase_stripe_price_id = 'price_other'
            WHERE stripe_session_id = 'cs_purchase'
        `)
	})

	t.Run("price_removal_rejected", func(t *testing.T) {
		rejectUpdate(t, `
            UPDATE billing_checkout_sessions
            SET purchase_stripe_price_id = NULL
            WHERE stripe_session_id = 'cs_purchase'
        `)
	})

	t.Run("owner_mutation_rejected", func(t *testing.T) {
		rejectUpdate(t, `
            UPDATE billing_checkout_sessions
            SET user_id = 999
            WHERE stripe_session_id = 'cs_purchase'
        `)
	})

	t.Run("actual_checkout_completion", func(t *testing.T) {
		completed, err := repo.MarkCheckoutSessionComplete(
			ctx, "cs_purchase", "cus_purchase", "sub_purchase",
		)

		if err != nil || !completed {
			t.Fatalf("completion failed: %v %v", completed, err)
		}

		assertPrice(t, "price_original")

		stored, err := repo.GetCheckoutSessionByStripeSessionID(
			ctx, "cs_purchase",
		)

		if err != nil {
			t.Fatal(err)
		}

		if stored.Status != "completed" ||
			stored.StripeSubscriptionID != "sub_purchase" {
			t.Fatal("checkout completion not persisted")
		}
	})

	t.Run("completion_replay_preserves_evidence", func(t *testing.T) {
		for i := 0; i < 5; i++ {
			completed, err := repo.MarkCheckoutSessionComplete(
				ctx, "cs_purchase", "cus_purchase", "sub_purchase",
			)

			if err != nil || completed {
				t.Fatalf("unsafe replay result: %v %v", completed, err)
			}

			assertPrice(t, "price_original")
		}
	})

	t.Run("retirement_preserves_completed_purchase", func(t *testing.T) {
		exec(t, `
            UPDATE subscription_plans
            SET is_active = FALSE
            WHERE id = 1
        `)

		assertPrice(t, "price_original")

		var count int

		if err := db.QueryRowContext(ctx, `
            SELECT COUNT(*)
            FROM subscription_plan_retirements
            WHERE plan_id = 1 AND status = 'pending'
        `).Scan(&count); err != nil {
			t.Fatal(err)
		}

		if count != 1 {
			t.Fatalf("expected one retirement, got %d", count)
		}
	})

	t.Run("late_checkout_preserves_original_price", func(t *testing.T) {
		late := &CheckoutSessionRecord{
			UserID:                30,
			PlanID:                1,
			StripeSessionID:       "cs_late",
			StripeCustomerID:      "cus_late",
			PurchaseStripePriceID: "price_original",
			Status:                "created",
		}

		if err := repo.SaveCheckoutSession(ctx, late); err != nil {
			t.Fatal(err)
		}

		price, err := repo.GetCheckoutPurchasePrice(ctx, late)

		if err != nil || price != "price_original" {
			t.Fatalf("late purchase evidence lost: %q %v", price, err)
		}

		var count int

		if err := db.QueryRowContext(ctx, `
            SELECT COUNT(*)
            FROM subscription_plan_retirements
            WHERE plan_id = 1 AND status <> 'completed'
        `).Scan(&count); err != nil {
			t.Fatal(err)
		}

		if count != 1 {
			t.Fatal("late checkout retirement queue not deduplicated")
		}
	})
}
