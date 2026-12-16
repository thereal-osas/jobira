package applications

import (
	"context"
	"database/sql"
	"testing"
	"time"

	"github.com/rodrigueghenda/jobira/internal/domain/billing"
)

func prepareAtomicPaymentTransition(
	t *testing.T,
	used int,
) (*sql.DB, context.Context) {
	t.Helper()

	db, ctx := prepareAtomicCancellation(t, used)

	if _, err := db.ExecContext(ctx,
		"UPDATE user_usage SET free_applications_used = $1 WHERE user_id = 20",
		used,
	); err != nil {
		t.Fatal(err)
	}

	atomicRollbackExec(t, ctx, db, `
        UPDATE subscription_plans
        SET stripe_price_id = 'price_atomic_transition'
        WHERE id = 100
    `)

	return db, ctx
}

func markAtomicPaymentPastDue(
	t *testing.T,
	ctx context.Context,
	db *sql.DB,
) {
	t.Helper()

	err := billing.NewSQLRepository(db).
		UpdateUserSubscriptionStatusByStripeIDs(
			ctx,
			"cus_atomic_fixture",
			"sub_atomic_fixture",
			"past_due",
		)

	if err != nil {
		t.Fatal(err)
	}

	atomicLiveCount(t, ctx, db, `
        SELECT COUNT(*)
        FROM user_subscriptions
        WHERE user_id = 20
          AND plan_id = 100
          AND status = 'past_due'
          AND stripe_subscription_id = 'sub_atomic_fixture'
    `, 1)
}

func renewAtomicPaymentTransition(
	t *testing.T,
	ctx context.Context,
	db *sql.DB,
	start time.Time,
	end time.Time,
) {
	t.Helper()

	err := billing.NewSQLRepository(db).
		RenewUserSubscriptionWithPlan(
			ctx,
			"cus_atomic_fixture",
			"sub_atomic_fixture",
			start,
			end,
			100,
			"price_atomic_transition",
		)

	if err != nil {
		t.Fatalf("Priced renewal failed: %v", err)
	}

	assertAtomicActivationState(t, ctx, db)
}

func TestAtomicPaymentTransitionLive_FailedExhaustedFree(t *testing.T) {
	db, ctx := prepareAtomicPaymentTransition(t, 5)

	markAtomicPaymentPastDue(t, ctx, db)

	app := atomicLiveApplication(10)

	err := NewSQLRepository(db).
		CreateWithApplicationUsage(
			ctx,
			app,
			ensureTransactionalApplicationAccess,
		)

	assertAtomicCancellationDenied(t, app, err)

	assertAtomicConcurrentCounters(
		t, ctx, db, 0, 5, 0,
	)
}

func TestAtomicPaymentTransitionLive_FailedRemainingFree(t *testing.T) {
	db, ctx := prepareAtomicPaymentTransition(t, 4)

	markAtomicPaymentPastDue(t, ctx, db)

	repo := NewSQLRepository(db)

	app := atomicLiveApplication(10)

	if err := repo.CreateWithApplicationUsage(
		ctx,
		app,
		ensureTransactionalApplicationAccess,
	); err != nil {
		t.Fatalf("Remaining free allowance lost: %v", err)
	}

	if app.ID == 0 || app.Status != "pending" {
		t.Fatal("Free application was not persisted")
	}

	assertAtomicConcurrentCounters(
		t, ctx, db, 1, 5, 1,
	)

	next := atomicLiveApplication(11)

	err := repo.CreateWithApplicationUsage(
		ctx,
		next,
		ensureTransactionalApplicationAccess,
	)

	assertAtomicCancellationDenied(t, next, err)

	assertAtomicConcurrentCounters(
		t, ctx, db, 1, 5, 1,
	)
}

func TestAtomicPaymentTransitionLive_PricedRenewalRestoresAccess(t *testing.T) {
	db, ctx := prepareAtomicPaymentTransition(t, 5)

	repo := NewSQLRepository(db)

	if err := repo.CreateWithApplicationUsage(
		ctx,
		atomicLiveApplication(10),
		ensureTransactionalApplicationAccess,
	); err != nil {
		t.Fatal(err)
	}

	assertAtomicConcurrentCounters(
		t, ctx, db, 1, 6, 1,
	)

	markAtomicPaymentPastDue(t, ctx, db)

	denied := atomicLiveApplication(11)

	err := repo.CreateWithApplicationUsage(
		ctx,
		denied,
		ensureTransactionalApplicationAccess,
	)

	assertAtomicCancellationDenied(t, denied, err)

	assertAtomicConcurrentCounters(
		t, ctx, db, 1, 6, 1,
	)

	start, end := atomicActivationPeriods()

	start = start.AddDate(0, 1, 0)
	end = end.AddDate(0, 1, 0)

	renewAtomicPaymentTransition(
		t, ctx, db, start, end,
	)

	assertAtomicConcurrentCounters(
		t, ctx, db, 1, 6, 1,
	)

	if err := repo.CreateWithApplicationUsage(
		ctx,
		atomicLiveApplication(11),
		ensureTransactionalApplicationAccess,
	); err != nil {
		t.Fatalf("Paid access was not restored: %v", err)
	}

	assertAtomicConcurrentCounters(
		t, ctx, db, 2, 7, 2,
	)
}

func TestAtomicPaymentTransitionLive_RepeatedRenewalPreservesUsage(t *testing.T) {
	db, ctx := prepareAtomicPaymentTransition(t, 5)

	repo := NewSQLRepository(db)

	if err := repo.CreateWithApplicationUsage(
		ctx,
		atomicLiveApplication(10),
		ensureTransactionalApplicationAccess,
	); err != nil {
		t.Fatal(err)
	}

	markAtomicPaymentPastDue(t, ctx, db)

	start, end := atomicActivationPeriods()

	start = start.AddDate(0, 1, 0)
	end = end.AddDate(0, 1, 0)

	renewAtomicPaymentTransition(
		t, ctx, db, start, end,
	)

	if err := repo.CreateWithApplicationUsage(
		ctx,
		atomicLiveApplication(11),
		ensureTransactionalApplicationAccess,
	); err != nil {
		t.Fatal(err)
	}

	assertAtomicConcurrentCounters(
		t, ctx, db, 2, 7, 2,
	)

	for i := 0; i < 5; i++ {
		renewAtomicPaymentTransition(
			t, ctx, db, start, end,
		)

		assertAtomicConcurrentCounters(
			t, ctx, db, 2, 7, 2,
		)
	}

	atomicLiveCount(t, ctx, db, `
        SELECT COUNT(*)
        FROM user_subscriptions
        WHERE user_id = 20
    `, 1)

	markAtomicPaymentPastDue(t, ctx, db)

	app := atomicLiveApplication(12)

	err := repo.CreateWithApplicationUsage(
		ctx,
		app,
		ensureTransactionalApplicationAccess,
	)

	assertAtomicCancellationDenied(t, app, err)

	assertAtomicConcurrentCounters(
		t, ctx, db, 2, 7, 2,
	)
}
