package billing

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"net/url"
	"os"
	"path/filepath"
	"sync"
	"testing"
	"time"

	_ "github.com/lib/pq"
)

func TestLivePlanRetirementRepository(t *testing.T) {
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
		t.Fatal("unsafe retirement test database")
	}

	ctx, cancel := context.WithTimeout(
		context.Background(), 90*time.Second,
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
		t.Fatalf("unsafe database: %s, %v", database, err)
	}

	err = admin.QueryRowContext(
		ctx,
		"SELECT version, dirty FROM public.schema_migrations",
	).Scan(&version, &dirty)

	if err != nil || (version != 43 && version != 74 && version != 78) || dirty {
		t.Fatalf("unexpected migration: %d, %v, %v",
			version, dirty, err)
	}

	schema := fmt.Sprintf(
		"retirement_test_%d", time.Now().UnixNano(),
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

	db.SetMaxOpenConns(12)

	var currentSchema string

	if err := db.QueryRowContext(
		ctx, "SELECT current_schema()",
	).Scan(&currentSchema); err != nil ||
		currentSchema != schema {
		t.Fatalf("unsafe schema: %s, %v",
			currentSchema, err)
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
        id BIGINT PRIMARY KEY, is_active BOOLEAN NOT NULL DEFAULT TRUE
    )`)

	exec(`INSERT INTO subscription_plans(id)
          VALUES (1), (2), (3)`)

	root := filepath.Join("..", "..", "..")

	var migration string

	if _, err := db.ExecContext(ctx, `
        ALTER TABLE subscription_plans
        ADD COLUMN IF NOT EXISTS is_active BOOLEAN
        NOT NULL DEFAULT TRUE;

        CREATE TABLE IF NOT EXISTS billing_checkout_sessions (
            id BIGSERIAL PRIMARY KEY,
            plan_id BIGINT NOT NULL,
            stripe_session_id TEXT NOT NULL UNIQUE,
            status TEXT NOT NULL, user_id BIGINT NOT NULL DEFAULT 1, stripe_customer_id TEXT);
    `); err != nil {
		t.Fatal(err)
	}

	err = filepath.WalkDir(
		root,
		func(path string, d os.DirEntry, err error) error {
			if err != nil {
				return err
			}

			if d.IsDir() && d.Name() == ".git" {
				return filepath.SkipDir
			}

			if d.Name() ==
				"000044_subscription_plan_retirement.up.sql" {
				if migration != "" {
					return errors.New("duplicate migration file")
				}
				migration = path
			}

			return nil
		},
	)

	if err != nil || migration == "" {
		t.Fatalf("migration discovery failed: %v", err)
	}

	content, err := os.ReadFile(migration)
	if err != nil {
		t.Fatal(err)
	}

	exec(string(content))

	repo := NewPlanRetirementRepository(db)

	enqueue := func(planID uint, commit bool) {
		t.Helper()

		tx, err := db.BeginTx(ctx, nil)
		if err != nil {
			t.Fatal(err)
		}
		defer tx.Rollback()

		if err := EnqueuePlanRetirement(
			ctx, tx, planID,
		); err != nil {
			t.Fatal(err)
		}

		if commit {
			if err := tx.Commit(); err != nil {
				t.Fatal(err)
			}
		}
	}

	count := func() int {
		t.Helper()

		var n int

		if err := db.QueryRowContext(
			ctx,
			"SELECT COUNT(*) FROM subscription_plan_retirements",
		).Scan(&n); err != nil {
			t.Fatal(err)
		}

		return n
	}

	t.Run("transaction_rollback", func(t *testing.T) {
		enqueue(1, false)

		if count() != 0 {
			t.Fatal("rolled-back retirement persisted")
		}
	})

	t.Run("duplicate_enqueue", func(t *testing.T) {
		enqueue(1, true)
		enqueue(1, true)

		if count() != 1 {
			t.Fatal("duplicate retirement persisted")
		}
	})

	var first PlanRetirementClaim
	var recovered PlanRetirementClaim

	t.Run("concurrent_worker_claim", func(t *testing.T) {
		var wg sync.WaitGroup

		claims := make(chan *PlanRetirementClaim, 10)
		failures := make(chan error, 10)

		for i := 0; i < 10; i++ {
			wg.Add(1)

			go func() {
				defer wg.Done()

				claim, err := repo.ClaimNext(
					ctx, time.Minute,
				)

				if err != nil {
					failures <- err
					return
				}

				if claim != nil {
					claims <- claim
				}
			}()
		}

		wg.Wait()
		close(claims)
		close(failures)

		for err := range failures {
			t.Error(err)
		}

		if len(claims) != 1 {
			t.Fatalf("expected one claim, got %d",
				len(claims))
		}

		first = *<-claims

		if first.PlanID != 1 || first.Attempts != 1 {
			t.Fatalf("invalid first claim: %+v", first)
		}
	})

	if first.ID == 0 {
		t.Fatal("worker claim prerequisite failed")
	}

	t.Run("active_lease_protection", func(t *testing.T) {
		claim, err := repo.ClaimNext(ctx, time.Minute)

		if err != nil || claim != nil {
			t.Fatalf("active lease bypass: %+v, %v",
				claim, err)
		}
	})

	t.Run("expired_lease_recovery", func(t *testing.T) {
		exec(`UPDATE subscription_plan_retirements
              SET locked_until = NOW() - INTERVAL '1 second'
              WHERE id = $1`, first.ID)

		claim, err := repo.ClaimNext(ctx, time.Minute)

		if err != nil || claim == nil {
			t.Fatalf("recovery failed: %+v, %v", claim, err)
		}

		recovered = *claim

		if recovered.ID != first.ID ||
			recovered.Attempts != first.Attempts+1 {
			t.Fatalf("invalid recovered claim: %+v",
				recovered)
		}
	})

	if recovered.ID == 0 {
		t.Fatal("lease recovery prerequisite failed")
	}

	t.Run("stale_worker_completion", func(t *testing.T) {
		if !errors.Is(
			repo.MarkCompleted(ctx, first),
			ErrInvalidRetirementClaim,
		) {
			t.Fatal("stale worker completed retirement")
		}
	})

	t.Run("stale_worker_retry", func(t *testing.T) {
		if !errors.Is(
			repo.MarkRetry(ctx, first),
			ErrInvalidRetirementClaim,
		) {
			t.Fatal("stale worker changed retry state")
		}
	})

	t.Run("retry_backoff", func(t *testing.T) {
		if err := repo.MarkRetry(ctx, recovered); err != nil {
			t.Fatal(err)
		}

		var status string
		var delayed bool

		err := db.QueryRowContext(
			ctx,
			`SELECT status, next_attempt_at > NOW()
             FROM subscription_plan_retirements
             WHERE id = $1`,
			recovered.ID,
		).Scan(&status, &delayed)

		if err != nil || status != "retry" || !delayed {
			t.Fatalf("invalid retry: %s, %v, %v",
				status, delayed, err)
		}
	})

	t.Run("premature_retry_rejected", func(t *testing.T) {
		claim, err := repo.ClaimNext(ctx, time.Minute)

		if err != nil || claim != nil {
			t.Fatalf("premature retry: %+v, %v", claim, err)
		}
	})

	t.Run("successful_retry_completion", func(t *testing.T) {
		exec(`UPDATE subscription_plan_retirements
              SET next_attempt_at = NOW() - INTERVAL '1 second'
              WHERE id = $1`, recovered.ID)

		claim, err := repo.ClaimNext(ctx, time.Minute)

		if err != nil || claim == nil {
			t.Fatalf("retry claim failed: %+v, %v", claim, err)
		}

		if err := repo.MarkCompleted(ctx, *claim); err != nil {
			t.Fatal(err)
		}

		var status string
		var completed bool

		err = db.QueryRowContext(
			ctx,
			`SELECT status, completed_at IS NOT NULL
             FROM subscription_plan_retirements
             WHERE id = $1`,
			claim.ID,
		).Scan(&status, &completed)

		if err != nil || status != "completed" || !completed {
			t.Fatalf("invalid completion: %s, %v, %v",
				status, completed, err)
		}
	})

	t.Run("completed_retirement_not_reclaimed", func(t *testing.T) {
		claim, err := repo.ClaimNext(ctx, time.Minute)

		if err != nil || claim != nil {
			t.Fatalf("completed retirement reclaimed: %+v, %v",
				claim, err)
		}
	})

	t.Run("new_retirement_after_completion", func(t *testing.T) {
		enqueue(1, true)

		if count() != 2 {
			t.Fatal("new retirement was not persisted")
		}
	})
}
