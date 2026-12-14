package accountclosure

import (
	"context"
	"database/sql"
	"fmt"
	"net/url"
	"os"
	"regexp"
	"sync"
	"testing"
	"time"

	_ "github.com/lib/pq"
)

func TestClosureResolutionRepositoryLive(t *testing.T) {
	dsn := os.Getenv("JOBIRA_CLOSURE_TEST_DATABASE_URL")
	if dsn == "" {
		t.Skip("isolated closure database not configured")
	}

	u, err := url.Parse(dsn)
	if err != nil || u == nil ||
		u.Hostname() != "localhost" ||
		u.Port() != "5433" ||
		!regexp.MustCompile(
			`^/jobira_closure_test_[0-9]{14}$`,
		).MatchString(u.Path) {
		t.Fatal("unsafe closure database")
	}

	ctx, cancel := context.WithTimeout(
		context.Background(), 90*time.Second,
	)
	defer cancel()

	db, err := sql.Open("postgres", dsn)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()

	var database string
	var version int
	var dirty bool

	err = db.QueryRowContext(ctx, `
        SELECT current_database(), version, dirty
        FROM schema_migrations
    `).Scan(&database, &version, &dirty)

	if err != nil ||
		"/"+database != u.Path ||
		version != 80 || dirty {
		t.Fatalf("invalid acceptance database: %v", err)
	}

	suffix := fmt.Sprint(time.Now().UnixNano())

	createUser := func(label string, closing bool) uint {
		t.Helper()

		var id uint
		email := "closure-" + label + "-" + suffix + "@example.invalid"

		err := db.QueryRowContext(ctx, `
            INSERT INTO users (
                full_name,email,password_hash,
                role,account_family,account_status
            )
            VALUES ($1,$2,$3,'client','household','active')
            RETURNING id
        `, "Closure Acceptance", email,
			"test-fixture-not-a-real-password",
		).Scan(&id)

		if err != nil {
			t.Fatal(err)
		}

		if closing {
			_, err = db.ExecContext(ctx, `
                UPDATE users
                SET account_status='closing',
                    closure_requested_at=NOW()
                WHERE id=$1
            `, id)

			if err != nil {
				t.Fatal(err)
			}
		}

		return id
	}

	owner := createUser("owner", true)
	foreign := createUser("foreign", true)
	active := createUser("active", false)

	var planID uint

	err = db.QueryRowContext(ctx, `
        SELECT id FROM subscription_plans
        WHERE plan_type='household'
          AND subscription_tier='legacy'
          AND is_active=TRUE
        LIMIT 1
    `).Scan(&planID)

	if err != nil {
		t.Fatal(err)
	}

	createSubscription := func(id uint, label string) ClosureSubscriptionTarget {
		t.Helper()

		target := ClosureSubscriptionTarget{
			UserID:         id,
			SubscriptionID: "sub_" + label + "_" + suffix,
			CustomerID:     "cus_" + label + "_" + suffix,
		}

		_, err := db.ExecContext(ctx, `
            INSERT INTO billing_customers (
                user_id,stripe_customer_id,email
            )
            VALUES ($1,$2,$3)
        `, id, target.CustomerID,
			label+"-"+suffix+"@example.invalid",
		)

		if err != nil {
			t.Fatal(err)
		}

		_, err = db.ExecContext(ctx, `
            INSERT INTO user_subscriptions (
                user_id,plan_id,status,
                stripe_subscription_id,
                current_period_start,current_period_end
            )
            VALUES (
                $1,$2,'active',$3,
                NOW()-INTERVAL '1 day',
                NOW()+INTERVAL '29 days'
            )
        `, id, planID, target.SubscriptionID)

		if err != nil {
			t.Fatal(err)
		}

		return target
	}

	target := createSubscription(owner, "owner")
	activeTarget := createSubscription(active, "active")
	foreignTarget := createSubscription(foreign, "foreign")

	repo := NewSQLRepository(db)

	evidence := SubscriptionCancellationEvidence{
		SubscriptionID:    target.SubscriptionID,
		CustomerID:        target.CustomerID,
		Status:            "active",
		CancelAtPeriodEnd: true,
	}

	countEvidence := func() int {
		t.Helper()
		var count int

		err := db.QueryRowContext(ctx, `
            SELECT COUNT(*)
            FROM account_closure_cancellation_evidence
            WHERE stripe_subscription_id=$1
        `, target.SubscriptionID).Scan(&count)

		if err != nil {
			t.Fatal(err)
		}

		return count
	}

	t.Run("01_owned_subscription", func(t *testing.T) {
		got, err := repo.LoadClosureSubscription(
			ctx, owner, target.SubscriptionID,
		)
		if err != nil || got != target {
			t.Fatalf("ownership resolution failed: %+v %v", got, err)
		}
	})

	t.Run("02_foreign_account_denied", func(t *testing.T) {
		_, err := repo.LoadClosureSubscription(
			ctx, foreign, target.SubscriptionID,
		)
		if err == nil {
			t.Fatal("foreign account accepted")
		}
	})

	t.Run("03_active_account_denied", func(t *testing.T) {
		_, err := repo.LoadClosureSubscription(
			ctx, active, activeTarget.SubscriptionID,
		)
		if err == nil {
			t.Fatal("active account accepted")
		}
	})

	t.Run("04_missing_subscription_denied", func(t *testing.T) {
		_, err := repo.LoadClosureSubscription(
			ctx, owner, "sub_missing_"+suffix,
		)
		if err == nil {
			t.Fatal("missing subscription accepted")
		}
	})

	t.Run("05_foreign_customer_denied", func(t *testing.T) {
		invalid := evidence
		invalid.CustomerID = foreignTarget.CustomerID

		if err := repo.SaveClosureCancellation(
			ctx, target, invalid,
		); err == nil {
			t.Fatal("foreign customer accepted")
		}
	})

	t.Run("06_unconfirmed_evidence_denied", func(t *testing.T) {
		invalid := evidence
		invalid.CancelAtPeriodEnd = false

		if err := repo.SaveClosureCancellation(
			ctx, target, invalid,
		); err == nil {
			t.Fatal("unconfirmed evidence accepted")
		}
	})

	t.Run("07_durable_evidence_insert", func(t *testing.T) {
		if err := repo.SaveClosureCancellation(
			ctx, target, evidence,
		); err != nil {
			t.Fatal(err)
		}

		if countEvidence() != 1 {
			t.Fatal("evidence not persisted")
		}
	})

	t.Run("08_idempotent_evidence_replay", func(t *testing.T) {
		if err := repo.SaveClosureCancellation(
			ctx, target, evidence,
		); err != nil {
			t.Fatal(err)
		}

		if countEvidence() != 1 {
			t.Fatal("duplicate evidence created")
		}
	})

	t.Run("09_forged_target_denied", func(t *testing.T) {
		invalid := target
		invalid.UserID = foreign

		if err := repo.SaveClosureCancellation(
			ctx, invalid, evidence,
		); err == nil {
			t.Fatal("forged ownership accepted")
		}
	})

	t.Run("10_paid_period_preserved", func(t *testing.T) {
		var status string
		var future bool

		err := db.QueryRowContext(ctx, `
            SELECT status,current_period_end > NOW()
            FROM user_subscriptions
            WHERE stripe_subscription_id=$1
        `, target.SubscriptionID).Scan(&status, &future)

		if err != nil || status != "active" || !future {
			t.Fatal("paid subscription was modified")
		}
	})

	t.Run("13_concurrent_evidence_replay", func(t *testing.T) {
		var wg sync.WaitGroup
		failures := make(chan error, 20)

		for i := 0; i < 20; i++ {
			wg.Add(1)

			go func() {
				defer wg.Done()
				failures <- repo.SaveClosureCancellation(
					ctx, target, evidence,
				)
			}()
		}

		wg.Wait()
		close(failures)

		for err := range failures {
			if err != nil {
				t.Error(err)
			}
		}

		if countEvidence() != 1 {
			t.Fatal("concurrent duplicate evidence created")
		}
	})

	t.Run("14_concurrent_foreign_owner_denied", func(t *testing.T) {
		var wg sync.WaitGroup
		results := make(chan error, 12)

		for i := 0; i < 12; i++ {
			wg.Add(1)

			go func() {
				defer wg.Done()
				forged := target
				forged.UserID = foreign

				results <- repo.SaveClosureCancellation(
					ctx, forged, evidence,
				)
			}()
		}

		wg.Wait()
		close(results)

		for err := range results {
			if err == nil {
				t.Error("foreign ownership accepted")
			}
		}

		if countEvidence() != 1 {
			t.Fatal("ownership evidence changed")
		}
	})

	t.Run("15_concurrent_customer_mismatch_denied", func(t *testing.T) {
		var wg sync.WaitGroup
		results := make(chan error, 12)

		for i := 0; i < 12; i++ {
			wg.Add(1)

			go func() {
				defer wg.Done()
				forged := evidence
				forged.CustomerID = foreignTarget.CustomerID

				results <- repo.SaveClosureCancellation(
					ctx, target, forged,
				)
			}()
		}

		wg.Wait()
		close(results)

		for err := range results {
			if err == nil {
				t.Error("foreign customer accepted")
			}
		}
	})

	t.Run("19_coordinated_sql_resolution", func(t *testing.T) {
		db.SetMaxOpenConns(1)

		resolver := &coordinatorTestResolver{}

		workflow := NewClosureResolutionWorkflow(
			repo, resolver,
		)

		coordinator := NewResolutionCoordinator(
			db, workflow,
		)

		got, err := coordinator.Resolve(
			ctx, target.UserID, target.SubscriptionID,
		)

		if err != nil {
			t.Fatal(err)
		}

		if got.SubscriptionID != target.SubscriptionID ||
			got.CustomerID != target.CustomerID ||
			!cancellationConfirmed(got) {
			t.Fatal("invalid coordinated evidence")
		}

		if resolver.calls.Load() != 1 ||
			countEvidence() != 1 {
			t.Fatal("unexpected coordinated persistence")
		}

		var status string

		err = db.QueryRowContext(ctx, `
        SELECT provider_status
        FROM account_closure_cancellation_evidence
        WHERE stripe_subscription_id=$1
    `, target.SubscriptionID).Scan(&status)

		if err != nil || status != "active" {
			t.Fatal("coordinated evidence not persisted")
		}
	})

	t.Run("20_coordinated_foreign_owner_denied", func(t *testing.T) {
		resolver := &coordinatorTestResolver{}

		coordinator := NewResolutionCoordinator(
			db,
			NewClosureResolutionWorkflow(repo, resolver),
		)

		_, err := coordinator.Resolve(
			ctx, foreign, target.SubscriptionID,
		)

		if err == nil || resolver.calls.Load() != 0 {
			t.Fatal("foreign owner reached provider")
		}
	})

	t.Run("21_coordinated_active_account_denied", func(t *testing.T) {
		resolver := &coordinatorTestResolver{}

		coordinator := NewResolutionCoordinator(
			db,
			NewClosureResolutionWorkflow(repo, resolver),
		)

		_, err := coordinator.Resolve(
			ctx, active, activeTarget.SubscriptionID,
		)

		if err == nil || resolver.calls.Load() != 0 {
			t.Fatal("active account reached provider")
		}
	})

	t.Run("22_coordinated_replay", func(t *testing.T) {
		resolver := &coordinatorTestResolver{}

		coordinator := NewResolutionCoordinator(
			db,
			NewClosureResolutionWorkflow(repo, resolver),
		)

		for i := 0; i < 3; i++ {
			if _, err := coordinator.Resolve(
				ctx, target.UserID, target.SubscriptionID,
			); err != nil {
				t.Fatal(err)
			}
		}

		if countEvidence() != 1 {
			t.Fatal("coordinated replay created duplicate evidence")
		}
	})

	t.Run("16_concurrent_terminal_transition", func(t *testing.T) {
		var wg sync.WaitGroup
		terminal := evidence
		terminal.Status = "canceled"
		terminal.CancelAtPeriodEnd = false

		results := make(chan error, 12)

		for i := 0; i < 12; i++ {
			wg.Add(1)

			go func() {
				defer wg.Done()

				results <- repo.SaveClosureCancellation(
					ctx, target, terminal,
				)
			}()
		}

		wg.Wait()
		close(results)

		for err := range results {
			if err != nil {
				t.Error(err)
			}
		}

		if countEvidence() != 1 {
			t.Fatal("duplicate terminal evidence")
		}
	})

	t.Run("17_concurrent_terminal_regression_denied", func(t *testing.T) {
		var wg sync.WaitGroup
		results := make(chan error, 20)

		for i := 0; i < 20; i++ {
			wg.Add(1)

			go func() {
				defer wg.Done()

				results <- repo.SaveClosureCancellation(
					ctx, target, evidence,
				)
			}()
		}

		wg.Wait()
		close(results)

		for err := range results {
			if err == nil {
				t.Error("terminal evidence regression accepted")
			}
		}
	})

	t.Run("18_final_concurrent_evidence_integrity", func(t *testing.T) {
		var userID uint
		var customerID, status string

		err := db.QueryRowContext(ctx, `
        SELECT user_id,stripe_customer_id,provider_status
        FROM account_closure_cancellation_evidence
        WHERE stripe_subscription_id=$1
    `, target.SubscriptionID).Scan(
			&userID, &customerID, &status,
		)

		if err != nil ||
			userID != target.UserID ||
			customerID != target.CustomerID ||
			status != "canceled" ||
			countEvidence() != 1 {
			t.Fatal("final evidence integrity failed")
		}
	})

	t.Run("11_terminal_evidence", func(t *testing.T) {
		terminal := evidence
		terminal.Status = "canceled"
		terminal.CancelAtPeriodEnd = false

		if err := repo.SaveClosureCancellation(
			ctx, target, terminal,
		); err != nil {
			t.Fatal(err)
		}

		var status string

		err := db.QueryRowContext(ctx, `
            SELECT provider_status
            FROM account_closure_cancellation_evidence
            WHERE stripe_subscription_id=$1
        `, target.SubscriptionID).Scan(&status)

		if err != nil || status != "canceled" {
			t.Fatal("terminal evidence not persisted")
		}
	})

	t.Run("12_terminal_regression_denied", func(t *testing.T) {
		if err := repo.SaveClosureCancellation(
			ctx, target, evidence,
		); err == nil {
			t.Fatal("terminal evidence regressed")
		}

		if countEvidence() != 1 {
			t.Fatal("unexpected evidence count")
		}
	})
}
