package applications

import (
	"context"
	"database/sql"
	"errors"
	"testing"

	"github.com/rodrigueghenda/jobira/internal/domain/billing"
	"github.com/rodrigueghenda/jobira/internal/domain/subscriptionaccess"
)

func prepareAtomicPaidAllowance(
	t *testing.T,
	used int,
	limit int,
) (*sql.DB, context.Context) {
	t.Helper()

	db, ctx := prepareAtomicActivation(t, used)

	_, err := db.ExecContext(ctx, `
        UPDATE subscription_plans
        SET application_limit = $1
        WHERE id = 100
    `, limit)

	if err != nil {
		t.Fatal(err)
	}

	start, end := atomicActivationPeriods()

	if err := billing.NewSQLRepository(db).
		ActivateUserSubscription(
			ctx,
			20,
			100,
			"sub_atomic_fixture",
			start,
			end,
		); err != nil {
		t.Fatal(err)
	}

	assertAtomicActivationState(t, ctx, db)

	return db, ctx
}

func TestAtomicPaidAllowanceLive_BeyondFreeLimit(t *testing.T) {
	db, ctx := prepareAtomicPaidAllowance(t, 5, 999999)

	results := runAtomicConcurrentRequests(
		ctx,
		db,
		[]uint{10, 11, 12, 13, 14, 15, 16, 17},
	)

	assertAtomicConcurrentResults(
		t, results, 8, nil,
	)

	assertAtomicConcurrentCounters(
		t, ctx, db, 8, 13, 8,
	)

	assertAtomicActivationState(t, ctx, db)
}

func TestAtomicPaidAllowanceLive_ConfiguredLimit(t *testing.T) {
	db, ctx := prepareAtomicPaidAllowance(t, 5, 7)

	results := runAtomicConcurrentRequests(
		ctx,
		db,
		[]uint{10, 11, 12, 13, 14, 15, 16, 17},
	)

	assertAtomicConcurrentResults(
		t,
		results,
		2,
		subscriptionaccess.ErrApplicationLimitReached,
	)

	assertAtomicConcurrentCounters(
		t, ctx, db, 2, 7, 2,
	)

	assertAtomicActivationState(t, ctx, db)
}

func TestAtomicPaidAllowanceLive_Duplicate(t *testing.T) {
	db, ctx := prepareAtomicPaidAllowance(t, 5, 999999)

	results := runAtomicConcurrentRequests(
		ctx,
		db,
		[]uint{10, 10, 10, 10, 10, 10, 10, 10},
	)

	assertAtomicConcurrentResults(
		t, results, 1, ErrAlreadyApplied,
	)

	assertAtomicConcurrentCounters(
		t, ctx, db, 1, 6, 1,
	)

	assertAtomicActivationState(t, ctx, db)
}

func TestAtomicPaidAllowanceLive_Exhausted(t *testing.T) {
	db, ctx := prepareAtomicPaidAllowance(t, 7, 7)

	atomicRollbackExec(t, ctx, db, `
        UPDATE user_daily_access
        SET applications_today = 3
        WHERE user_id = 20
          AND access_date = CURRENT_DATE
    `)

	results := runAtomicConcurrentRequests(
		ctx,
		db,
		[]uint{10, 11, 12, 13, 14, 15, 16, 17},
	)

	assertAtomicConcurrentResults(
		t,
		results,
		0,
		subscriptionaccess.ErrApplicationLimitReached,
	)

	assertAtomicConcurrentCounters(
		t, ctx, db, 0, 7, 3,
	)

	app := atomicLiveApplication(18)

	err := NewSQLRepository(db).
		CreateWithApplicationUsage(
			ctx,
			app,
			ensureTransactionalApplicationAccess,
		)

	if !errors.Is(
		err, subscriptionaccess.ErrApplicationLimitReached,
	) {
		t.Fatalf("Expected exhausted paid allowance, got %v", err)
	}

	if app.ID != 0 ||
		app.Status != "" ||
		!app.CreatedAt.IsZero() ||
		!app.UpdatedAt.IsZero() {
		t.Fatal("Rejected application was mutated")
	}

	assertAtomicConcurrentCounters(
		t, ctx, db, 0, 7, 3,
	)

	assertAtomicActivationState(t, ctx, db)
}
