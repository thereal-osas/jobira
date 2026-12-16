package accountclosure

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"github.com/rodrigueghenda/jobira/internal/bookingsecurity"
	"net/url"
	"os"
	"regexp"
	"testing"
	"time"

	"github.com/lib/pq"
)

func TestFinalClosureLifecycleLive(t *testing.T) {
	dsn := os.Getenv("JOBIRA_CLOSURE_TEST_DATABASE_URL")
	if dsn == "" {
		t.Skip("isolated closure database required")
	}

	uri, err := url.Parse(dsn)
	if err != nil {
		t.Fatal(err)
	}

	if uri.Hostname() != "localhost" ||
		uri.Port() != "5433" ||
		!regexp.MustCompile(
			`^/jobira_closure_test_[0-9]{14}$`,
		).MatchString(uri.Path) {
		t.Fatal("unsafe closure database")
	}

	db, err := sql.Open("postgres", dsn)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()

	db.SetMaxOpenConns(4)

	ctx, cancel := context.WithTimeout(
		context.Background(), 90*time.Second,
	)
	defer cancel()

	var database string
	var version int
	var dirty bool

	if err := db.QueryRowContext(
		ctx, `SELECT current_database()`,
	).Scan(&database); err != nil {
		t.Fatal(err)
	}

	if "/"+database != uri.Path {
		t.Fatal("database identity mismatch")
	}

	if err := db.QueryRowContext(ctx, `
        SELECT version, dirty FROM schema_migrations
    `).Scan(&version, &dirty); err != nil {
		t.Fatal(err)
	}

	if version != 80 || dirty {
		t.Fatal("migration 80 clean database required")
	}

	repo := NewSQLRepository(db)
	stamp := time.Now().UnixNano()
	sequence := 0

	fixture := func(
		t *testing.T,
		role string,
		family any,
	) uint {
		t.Helper()
		sequence++

		var id uint

		err := db.QueryRowContext(ctx, `
            INSERT INTO users (
                full_name, email, password_hash,
                role, account_family, account_status
            )
            VALUES ($1,$2,$3,$4,$5,'active')
            RETURNING id
        `,
			"Closure acceptance fixture",
			fmt.Sprintf(
				"closure-%d-%d@example.invalid",
				stamp, sequence,
			),
			"isolated-test-password-hash",
			role, family,
		).Scan(&id)

		if err != nil {
			t.Fatal(err)
		}

		return id
	}

	status := func(t *testing.T, id uint) string {
		t.Helper()

		var state string
		err := db.QueryRowContext(ctx, `
            SELECT account_status FROM users WHERE id=$1
        `, id).Scan(&state)

		if err != nil {
			t.Fatal(err)
		}

		return state
	}

	auditCount := func(t *testing.T, id uint) int {
		t.Helper()

		var count int

		err := db.QueryRowContext(ctx, `
            SELECT COUNT(*)
            FROM admin_audit_logs
            WHERE target_type='user'
              AND target_id=$1
              AND action='account_closure_completed'
        `, id).Scan(&count)

		if err != nil {
			t.Fatal(err)
		}

		return count
	}

	admin := fixture(t, "admin", nil)
	ordinary := fixture(t, "client", "household")

	families := []struct {
		role   string
		family string
	}{
		{"cleaner", "solo"},
		{"cleaner", "duo"},
		{"cleaner", "small_team"},
		{"company", "company"},
		{"recruiter", "recruiter"},
		{"client", "household"},
		{"client", "business_client"},
	}

	for index, family := range families {
		t.Run(fmt.Sprintf(
			"%02d_%s_lifecycle", index+1, family.family,
		), func(t *testing.T) {
			id := fixture(t, family.role, family.family)

			state, err := repo.Request(ctx, id)
			if err != nil || string(state) != "closing" {
				t.Fatalf("request: %s %v", state, err)
			}

			if status(t, id) != "closing" {
				t.Fatal("closing state not persisted")
			}

			state, err = repo.CompleteProtectedClosureByAdmin(
				ctx, id, admin, "Lifecycle acceptance",
			)

			if err != nil || string(state) != "closed" {
				t.Fatalf("completion: %s %v", state, err)
			}

			if status(t, id) != "closed" {
				t.Fatal("closed state not persisted")
			}

			if auditCount(t, id) != 1 {
				t.Fatal("expected exactly one completion audit")
			}

			var actor uint
			var reason string

			err = db.QueryRowContext(ctx, `
                SELECT admin_user_id, reason
                FROM admin_audit_logs
                WHERE target_type='user'
                  AND target_id=$1
                  AND action='account_closure_completed'
            `, id).Scan(&actor, &reason)

			if err != nil || actor != admin ||
				reason != "Lifecycle acceptance" {
				t.Fatal("incorrect audit identity")
			}
		})
	}

	t.Run("08_admin_self_closure_denied", func(t *testing.T) {
		_, err := repo.Request(ctx, admin)

		if err == nil || status(t, admin) != "active" {
			t.Fatal("administrator closure was not rejected")
		}
	})

	t.Run("09_non_admin_completion_denied", func(t *testing.T) {
		id := fixture(t, "client", "household")

		if _, err := repo.Request(ctx, id); err != nil {
			t.Fatal(err)
		}

		_, err := repo.CompleteProtectedClosureByAdmin(
			ctx, id, ordinary, "Unauthorized attempt",
		)

		if !errors.Is(err, ErrClosureSupportForbidden) {
			t.Fatalf("expected forbidden, got %v", err)
		}

		if status(t, id) != "closing" ||
			auditCount(t, id) != 0 {
			t.Fatal("unauthorized completion changed state")
		}
	})

	t.Run("10_suspended_admin_denied", func(t *testing.T) {
		suspended := fixture(t, "admin", nil)
		id := fixture(t, "client", "household")

		if _, err := db.ExecContext(ctx, `
            UPDATE users SET account_status='suspended'
            WHERE id=$1
        `, suspended); err != nil {
			t.Fatal(err)
		}

		if _, err := repo.Request(ctx, id); err != nil {
			t.Fatal(err)
		}

		_, err := repo.CompleteProtectedClosureByAdmin(
			ctx, id, suspended, "Unauthorized attempt",
		)

		if !errors.Is(err, ErrClosureSupportForbidden) {
			t.Fatalf("expected forbidden, got %v", err)
		}

		if status(t, id) != "closing" ||
			auditCount(t, id) != 0 {
			t.Fatal("suspended administrator changed state")
		}
	})

	t.Run("11_duplicate_completion_idempotent", func(t *testing.T) {
		id := fixture(t, "client", "household")

		if _, err := repo.Request(ctx, id); err != nil {
			t.Fatal(err)
		}

		for i := 0; i < 3; i++ {
			state, err := repo.CompleteProtectedClosureByAdmin(
				ctx, id, admin, "Idempotency acceptance",
			)

			if err != nil || string(state) != "closed" {
				t.Fatalf("completion: %s %v", state, err)
			}
		}

		if auditCount(t, id) != 1 {
			t.Fatal("duplicate completion audit")
		}
	})

	t.Run("12_audit_failure_rolls_back_closure", func(t *testing.T) {
		id := fixture(t, "client", "household")

		if _, err := repo.Request(ctx, id); err != nil {
			t.Fatal(err)
		}

		_, err := db.ExecContext(ctx, fmt.Sprintf(`
            CREATE FUNCTION closure_acceptance_reject_audit()
            RETURNS trigger LANGUAGE plpgsql AS $$
            BEGIN
                IF NEW.target_id = %d
                   AND NEW.action = 'account_closure_completed'
                THEN
                    RAISE EXCEPTION 'synthetic audit failure';
                END IF;
                RETURN NEW;
            END;
            $$;

            CREATE TRIGGER closure_acceptance_reject_audit
            BEFORE INSERT ON admin_audit_logs
            FOR EACH ROW
            EXECUTE FUNCTION closure_acceptance_reject_audit();
        `, id))

		if err != nil {
			t.Fatal(err)
		}

		defer db.ExecContext(context.Background(), `
            DROP TRIGGER IF EXISTS closure_acceptance_reject_audit
            ON admin_audit_logs;
            DROP FUNCTION IF EXISTS closure_acceptance_reject_audit();
        `)

		_, err = repo.CompleteProtectedClosureByAdmin(
			ctx, id, admin, "Audit rollback acceptance",
		)

		if err == nil {
			t.Fatal("audit failure did not prevent completion")
		}

		if status(t, id) != "closing" ||
			auditCount(t, id) != 0 {
			t.Fatal("closure was not rolled back")
		}
	})

	var planID uint

	if err := db.QueryRowContext(ctx, `
        SELECT id
        FROM subscription_plans
        WHERE plan_type='household'
          AND is_active=TRUE
        ORDER BY id
        LIMIT 1
    `).Scan(&planID); err != nil {
		t.Fatal(err)
	}

	financialFixture := func(t *testing.T) (
		uint, string, string,
	) {
		t.Helper()

		id := fixture(t, "client", "household")
		subscriptionID := fmt.Sprintf("sub_final_%d_%d", stamp, id)
		customerID := fmt.Sprintf("cus_final_%d_%d", stamp, id)

		_, err := db.ExecContext(ctx, `
            INSERT INTO billing_customers (
                user_id, stripe_customer_id, email
            )
            SELECT id, $2, email
            FROM users
            WHERE id=$1
        `, id, customerID)

		if err != nil {
			t.Fatal(err)
		}

		_, err = db.ExecContext(ctx, `
            INSERT INTO user_subscriptions (
                user_id, plan_id, status,
                stripe_subscription_id,
                current_period_start,
                current_period_end
            )
            VALUES (
                $1,$2,'active',$3,
                NOW(),NOW()+INTERVAL '30 days'
            )
        `, id, planID, subscriptionID)

		if err != nil {
			t.Fatal(err)
		}

		if _, err := repo.Request(ctx, id); err != nil {
			t.Fatal(err)
		}

		return id, subscriptionID, customerID
	}

	setTerminal := func(t *testing.T, id uint) {
		t.Helper()

		_, err := db.ExecContext(ctx, `
            UPDATE user_subscriptions
            SET status='cancelled'
            WHERE user_id=$1
        `, id)

		if err != nil {
			t.Fatal(err)
		}
	}

	evidenceCount := func(t *testing.T, id uint) int {
		t.Helper()

		var count int

		err := db.QueryRowContext(ctx, `
            SELECT COUNT(*)
            FROM account_closure_cancellation_evidence
            WHERE user_id=$1
        `, id).Scan(&count)

		if err != nil {
			t.Fatal(err)
		}

		return count
	}

	resolve := func(
		id uint,
		subscriptionID string,
		actor uint,
		provider *finalLifecycleResolver,
	) (SubscriptionCancellationEvidence, error) {
		workflow := NewClosureResolutionWorkflow(repo, provider)
		coordinator := NewResolutionCoordinator(db, workflow)

		return coordinator.ResolveByAdmin(
			ctx, id, subscriptionID, actor,
			"Final financial acceptance",
		)
	}

	expectBlocked := func(t *testing.T, id uint) {
		t.Helper()

		_, err := repo.CompleteProtectedClosureByAdmin(
			ctx, id, admin, "Financial completion attempt",
		)

		if !errors.Is(err, ErrOutstandingObligations) {
			t.Fatalf("expected outstanding obligations, got %v", err)
		}

		if status(t, id) != "closing" || auditCount(t, id) != 0 {
			t.Fatal("financial protection changed account state")
		}
	}

	t.Run("13_financial_active_subscription", func(t *testing.T) {
		id, _, _ := financialFixture(t)
		expectBlocked(t, id)
	})

	t.Run("14_terminal_without_provider_evidence", func(t *testing.T) {
		id, _, _ := financialFixture(t)
		setTerminal(t, id)
		expectBlocked(t, id)
	})

	t.Run("15_scheduled_cancellation_preserves_obligation", func(t *testing.T) {
		id, sub, _ := financialFixture(t)

		provider := &finalLifecycleResolver{status: "active"}

		evidence, err := resolve(id, sub, admin, provider)
		if err != nil || !evidence.CancelAtPeriodEnd {
			t.Fatalf("scheduled resolution failed: %v", err)
		}

		if evidenceCount(t, id) != 1 {
			t.Fatal("scheduled evidence missing")
		}

		expectBlocked(t, id)
	})

	t.Run("16_local_terminal_scheduled_provider", func(t *testing.T) {
		id, sub, _ := financialFixture(t)

		provider := &finalLifecycleResolver{status: "active"}

		if _, err := resolve(id, sub, admin, provider); err != nil {
			t.Fatal(err)
		}

		setTerminal(t, id)
		expectBlocked(t, id)
	})

	t.Run("17_provider_terminal_local_active", func(t *testing.T) {
		id, sub, _ := financialFixture(t)

		provider := &finalLifecycleResolver{status: "canceled"}

		if _, err := resolve(id, sub, admin, provider); err != nil {
			t.Fatal(err)
		}

		expectBlocked(t, id)
	})

	t.Run("18_both_terminal_completion", func(t *testing.T) {
		id, sub, _ := financialFixture(t)

		provider := &finalLifecycleResolver{status: "canceled"}

		if _, err := resolve(id, sub, admin, provider); err != nil {
			t.Fatal(err)
		}

		setTerminal(t, id)

		state, err := repo.CompleteProtectedClosureByAdmin(
			ctx, id, admin, "Financial obligations resolved",
		)

		if err != nil || string(state) != "closed" {
			t.Fatalf("completion failed: %s %v", state, err)
		}

		if evidenceCount(t, id) != 1 || auditCount(t, id) != 1 {
			t.Fatal("protected financial history missing")
		}
	})

	t.Run("19_non_admin_resolution_denied", func(t *testing.T) {
		id, sub, _ := financialFixture(t)
		provider := &finalLifecycleResolver{status: "canceled"}

		_, err := resolve(id, sub, ordinary, provider)

		if !errors.Is(err, ErrClosureSupportForbidden) ||
			provider.calls != 0 || evidenceCount(t, id) != 0 {
			t.Fatalf("unauthorized resolution: %v", err)
		}
	})

	t.Run("20_suspended_admin_resolution_denied", func(t *testing.T) {
		id, sub, _ := financialFixture(t)
		actor := fixture(t, "admin", nil)

		if _, err := db.ExecContext(ctx, `
            UPDATE users SET account_status='suspended'
            WHERE id=$1
        `, actor); err != nil {
			t.Fatal(err)
		}

		provider := &finalLifecycleResolver{status: "canceled"}

		_, err := resolve(id, sub, actor, provider)

		if !errors.Is(err, ErrClosureSupportForbidden) ||
			provider.calls != 0 || evidenceCount(t, id) != 0 {
			t.Fatalf("suspended resolution: %v", err)
		}
	})

	t.Run("21_foreign_subscription_denied", func(t *testing.T) {
		id, _, _ := financialFixture(t)
		_, foreignSub, _ := financialFixture(t)

		provider := &finalLifecycleResolver{status: "canceled"}

		_, err := resolve(id, foreignSub, admin, provider)

		if !errors.Is(err, ErrInvalidSubscription) ||
			provider.calls != 0 || evidenceCount(t, id) != 0 {
			t.Fatalf("foreign resolution: %v", err)
		}
	})

	t.Run("22_provider_failure_preserves_state", func(t *testing.T) {
		id, sub, _ := financialFixture(t)

		provider := &finalLifecycleResolver{
			failure: errors.New("synthetic provider failure"),
		}

		_, err := resolve(id, sub, admin, provider)

		if err == nil || provider.calls != 1 ||
			evidenceCount(t, id) != 0 {
			t.Fatal("provider failure was not protected")
		}

		expectBlocked(t, id)
	})

	t.Run("23_resolution_audit_identity", func(t *testing.T) {
		id, sub, _ := financialFixture(t)
		provider := &finalLifecycleResolver{status: "canceled"}

		if _, err := resolve(id, sub, admin, provider); err != nil {
			t.Fatal(err)
		}

		var actor uint
		var reason, recordedSubscription string

		err := db.QueryRowContext(ctx, `
            SELECT admin_user_id, reason,
                   new_state->>'subscription_id'
            FROM admin_audit_logs
            WHERE target_type='user'
              AND target_id=$1
              AND action='account_closure_subscription_resolved'
        `, id).Scan(&actor, &reason, &recordedSubscription)

		if err != nil || actor != admin ||
			reason != "Final financial acceptance" ||
			recordedSubscription != sub {
			t.Fatalf("incorrect resolution audit: %v", err)
		}
	})

	t.Run("24_resolution_audit_failure_and_recovery", func(t *testing.T) {
		id, sub, _ := financialFixture(t)

		_, err := db.ExecContext(ctx, fmt.Sprintf(`
            CREATE FUNCTION closure_financial_reject_audit()
            RETURNS trigger LANGUAGE plpgsql AS $$
            BEGIN
                IF NEW.target_id = %d
                   AND NEW.action =
                       'account_closure_subscription_resolved'
                THEN
                    RAISE EXCEPTION 'synthetic resolution audit failure';
                END IF;
                RETURN NEW;
            END;
            $$;

            CREATE TRIGGER closure_financial_reject_audit
            BEFORE INSERT ON admin_audit_logs
            FOR EACH ROW
            EXECUTE FUNCTION closure_financial_reject_audit();
        `, id))

		if err != nil {
			t.Fatal(err)
		}

		cleanup := func() {
			_, err := db.ExecContext(ctx, `
                DROP TRIGGER IF EXISTS closure_financial_reject_audit
                ON admin_audit_logs;
                DROP FUNCTION IF EXISTS closure_financial_reject_audit();
            `)

			if err != nil {
				t.Fatal(err)
			}
		}

		defer cleanup()

		provider := &finalLifecycleResolver{status: "canceled"}

		_, err = resolve(id, sub, admin, provider)

		if err == nil || provider.calls != 1 ||
			evidenceCount(t, id) != 0 {
			t.Fatal("resolution evidence was not rolled back")
		}

		cleanup()

		if _, err := resolve(id, sub, admin, provider); err != nil {
			t.Fatal(err)
		}

		if provider.calls != 2 || evidenceCount(t, id) != 1 {
			t.Fatal("resolution recovery failed")
		}
	})

	secondDB, err := sql.Open("postgres", dsn)
	if err != nil {
		t.Fatal(err)
	}
	defer secondDB.Close()

	secondDB.SetMaxOpenConns(2)

	expectLockTimeout := func(t *testing.T, err error) {
		t.Helper()

		var pgErr *pq.Error

		if !errors.As(err, &pgErr) ||
			string(pgErr.Code) != "55P03" {
			t.Fatalf("expected lock timeout, got %v", err)
		}
	}

	t.Run("25_booking_lock_blocks_closure", func(t *testing.T) {
		client := fixture(t, "client", "household")
		cleaner := fixture(t, "cleaner", "solo")

		tx, err := db.BeginTx(ctx, nil)
		if err != nil {
			t.Fatal(err)
		}
		defer tx.Rollback()

		if err := bookingsecurity.LockBookingUsers(
			ctx, tx, client, cleaner,
		); err != nil {
			t.Fatal(err)
		}

		contender, err := secondDB.BeginTx(ctx, nil)
		if err != nil {
			t.Fatal(err)
		}
		defer contender.Rollback()

		if _, err := contender.ExecContext(ctx,
			`SET LOCAL lock_timeout='150ms'`,
		); err != nil {
			t.Fatal(err)
		}

		_, err = contender.ExecContext(ctx, `
            UPDATE users
            SET account_status='closing',
                closure_requested_at=NOW()
            WHERE id=$1
        `, client)

		expectLockTimeout(t, err)

		if err := contender.Rollback(); err != nil {
			t.Fatal(err)
		}

		if err := tx.Commit(); err != nil {
			t.Fatal(err)
		}

		state, err := repo.Request(ctx, client)

		if err != nil || string(state) != "closing" {
			t.Fatalf("closure retry failed: %s %v", state, err)
		}
	})

	t.Run("26_closure_lock_blocks_new_booking", func(t *testing.T) {
		client := fixture(t, "client", "household")
		cleaner := fixture(t, "cleaner", "solo")

		tx, err := db.BeginTx(ctx, nil)
		if err != nil {
			t.Fatal(err)
		}
		defer tx.Rollback()

		if _, err := tx.ExecContext(ctx, `
            UPDATE users
            SET account_status='closing',
                closure_requested_at=NOW()
            WHERE id=$1
        `, client); err != nil {
			t.Fatal(err)
		}

		contender, err := secondDB.BeginTx(ctx, nil)
		if err != nil {
			t.Fatal(err)
		}
		defer contender.Rollback()

		if _, err := contender.ExecContext(ctx,
			`SET LOCAL lock_timeout='150ms'`,
		); err != nil {
			t.Fatal(err)
		}

		err = bookingsecurity.LockBookingUsers(
			ctx, contender, client, cleaner,
		)

		expectLockTimeout(t, err)

		if err := contender.Rollback(); err != nil {
			t.Fatal(err)
		}

		if err := tx.Commit(); err != nil {
			t.Fatal(err)
		}

		retry, err := secondDB.BeginTx(ctx, nil)
		if err != nil {
			t.Fatal(err)
		}
		defer retry.Rollback()

		err = bookingsecurity.LockBookingUsers(
			ctx, retry, client, cleaner,
		)

		if !errors.Is(err, bookingsecurity.ErrForbidden) {
			t.Fatalf("closing account accepted: %v", err)
		}
	})

	t.Run("27_closure_rollback_releases_booking", func(t *testing.T) {
		client := fixture(t, "client", "household")
		cleaner := fixture(t, "cleaner", "solo")

		tx, err := db.BeginTx(ctx, nil)
		if err != nil {
			t.Fatal(err)
		}
		defer tx.Rollback()

		if _, err := tx.ExecContext(ctx, `
            UPDATE users
            SET account_status='closing',
                closure_requested_at=NOW()
            WHERE id=$1
        `, client); err != nil {
			t.Fatal(err)
		}

		if err := tx.Rollback(); err != nil {
			t.Fatal(err)
		}

		retry, err := secondDB.BeginTx(ctx, nil)
		if err != nil {
			t.Fatal(err)
		}
		defer retry.Rollback()

		if err := bookingsecurity.LockBookingUsers(
			ctx, retry, client, cleaner,
		); err != nil {
			t.Fatal(err)
		}

		if status(t, client) != "active" {
			t.Fatal("rolled back closure changed account")
		}
	})

	t.Run("28_cross_pool_resolution_contention", func(t *testing.T) {
		id, sub, _ := financialFixture(t)

		provider := &finalBlockingResolver{
			entered: make(chan struct{}),
			release: make(chan struct{}),
		}

		first := NewResolutionCoordinator(
			db,
			NewClosureResolutionWorkflow(repo, provider),
		)

		secondProvider := &finalLifecycleResolver{
			status: "canceled",
		}

		second := NewResolutionCoordinator(
			secondDB,
			NewClosureResolutionWorkflow(
				NewSQLRepository(secondDB),
				secondProvider,
			),
		)

		result := make(chan error, 1)

		runCtx, cancel := context.WithTimeout(
			ctx, 10*time.Second,
		)
		defer cancel()

		go func() {
			_, err := first.ResolveByAdmin(
				runCtx, id, sub, admin,
				"First concurrent resolution",
			)
			result <- err
		}()

		select {
		case <-provider.entered:
		case <-runCtx.Done():
			t.Fatal("first provider was not reached")
		}

		_, err := second.ResolveByAdmin(
			runCtx, id, sub, admin,
			"Second concurrent resolution",
		)

		close(provider.release)

		select {
		case firstErr := <-result:
			if firstErr != nil {
				t.Fatal(firstErr)
			}
		case <-runCtx.Done():
			t.Fatal("first resolution did not finish")
		}

		if !errors.Is(err, ErrResolutionBusy) {
			t.Fatalf("expected concurrent rejection, got %v", err)
		}

		if secondProvider.calls != 0 ||
			evidenceCount(t, id) != 1 {
			t.Fatal("duplicate provider operation")
		}

		if _, err := second.ResolveByAdmin(
			ctx, id, sub, admin,
			"Resolution retry",
		); err != nil {
			t.Fatal(err)
		}

		if secondProvider.calls != 1 ||
			evidenceCount(t, id) != 1 {
			t.Fatal("retry did not preserve evidence uniqueness")
		}
	})
}

type finalLifecycleResolver struct {
	status  string
	failure error
	calls   int
}

func (r *finalLifecycleResolver) Resolve(
	ctx context.Context,
	subscriptionID string,
	customerID string,
) (SubscriptionCancellationEvidence, error) {
	r.calls++

	if r.failure != nil {
		return SubscriptionCancellationEvidence{}, r.failure
	}

	return SubscriptionCancellationEvidence{
		SubscriptionID:    subscriptionID,
		CustomerID:        customerID,
		Status:            r.status,
		CancelAtPeriodEnd: r.status == "active",
	}, nil
}

type finalBlockingResolver struct {
	entered chan struct{}
	release chan struct{}
}

func (r *finalBlockingResolver) Resolve(
	ctx context.Context,
	subscriptionID string,
	customerID string,
) (SubscriptionCancellationEvidence, error) {
	close(r.entered)

	select {
	case <-r.release:
	case <-ctx.Done():
		return SubscriptionCancellationEvidence{}, ctx.Err()
	}

	return SubscriptionCancellationEvidence{
		SubscriptionID: subscriptionID,
		CustomerID:     customerID,
		Status:         "canceled",
	}, nil
}
