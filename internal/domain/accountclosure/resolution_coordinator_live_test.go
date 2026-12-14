package accountclosure

import (
	"context"
	"database/sql"
	"errors"
	"net/url"
	"os"
	"sync/atomic"
	"testing"
	"time"

	_ "github.com/lib/pq"
)

type coordinatorTestStore struct {
	target  ClosureSubscriptionTarget
	loads   atomic.Int32
	saves   atomic.Int32
	saveErr error
}

func (s *coordinatorTestStore) LoadClosureSubscription(
	ctx context.Context,
	userID uint,
	subscriptionID string,
) (ClosureSubscriptionTarget, error) {
	s.loads.Add(1)

	if userID != s.target.UserID ||
		subscriptionID != s.target.SubscriptionID {
		return ClosureSubscriptionTarget{}, ErrInvalidSubscription
	}

	return s.target, nil
}

func (s *coordinatorTestStore) SaveClosureCancellation(
	ctx context.Context,
	target ClosureSubscriptionTarget,
	evidence SubscriptionCancellationEvidence,
) error {
	s.saves.Add(1)
	return s.saveErr
}

type coordinatorTestResolver struct {
	calls   atomic.Int32
	entered chan struct{}
	release chan struct{}
	failure error
}

func (r *coordinatorTestResolver) Resolve(
	ctx context.Context,
	subscriptionID string,
	customerID string,
) (SubscriptionCancellationEvidence, error) {
	r.calls.Add(1)

	if r.entered != nil {
		select {
		case r.entered <- struct{}{}:
		case <-ctx.Done():
			return SubscriptionCancellationEvidence{}, ctx.Err()
		}
	}

	if r.release != nil {
		select {
		case <-r.release:
		case <-ctx.Done():
			return SubscriptionCancellationEvidence{}, ctx.Err()
		}
	}

	if r.failure != nil {
		return SubscriptionCancellationEvidence{}, r.failure
	}

	return SubscriptionCancellationEvidence{
		SubscriptionID:    subscriptionID,
		CustomerID:        customerID,
		Status:            "active",
		CancelAtPeriodEnd: true,
	}, nil
}

func TestClosureCoordinatorLive(t *testing.T) {
	dsn := os.Getenv("JOBIRA_COORDINATOR_TEST_DATABASE_URL")

	if dsn == "" {
		t.Skip("isolated coordinator database unavailable")
	}

	u, err := url.Parse(dsn)

	if err != nil || u == nil ||
		u.Hostname() != "localhost" ||
		u.Port() != "5433" ||
		u.Path != "/jobira_talent_test_20261212182541" {
		t.Fatal("unsafe coordinator database")
	}

	ctx, cancel := context.WithTimeout(
		context.Background(), 60*time.Second,
	)
	defer cancel()

	db, err := sql.Open("postgres", dsn)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()

	db2, err := sql.Open("postgres", dsn)
	if err != nil {
		t.Fatal(err)
	}
	defer db2.Close()

	db.SetMaxOpenConns(4)
	db2.SetMaxOpenConns(4)

	var database string

	if err := db.QueryRowContext(
		ctx, "SELECT current_database()",
	).Scan(&database); err != nil ||
		database != "jobira_talent_test_20261212182541" {
		t.Fatal("database identity verification failed")
	}

	target := ClosureSubscriptionTarget{
		UserID:         1,
		SubscriptionID: "sub_coordinator_acceptance",
		CustomerID:     "cus_coordinator_acceptance",
	}

	makeCoordinator := func(
		pool *sql.DB,
		target ClosureSubscriptionTarget,
		resolver *coordinatorTestResolver,
		saveErr error,
	) (*ResolutionCoordinator, *coordinatorTestStore) {
		store := &coordinatorTestStore{
			target:  target,
			saveErr: saveErr,
		}

		workflow := NewClosureResolutionWorkflow(
			store, resolver,
		)

		return NewResolutionCoordinator(
			pool, workflow,
		), store
	}

	resolve := func(c *ResolutionCoordinator) error {
		_, err := c.Resolve(
			ctx, target.UserID, target.SubscriptionID,
		)
		return err
	}

	t.Run("01_successful_resolution", func(t *testing.T) {
		r := &coordinatorTestResolver{}
		c, s := makeCoordinator(db, target, r, nil)

		if err := resolve(c); err != nil {
			t.Fatal(err)
		}

		if r.calls.Load() != 1 || s.saves.Load() != 1 {
			t.Fatal("unexpected resolution operations")
		}
	})

	t.Run("02_cross_pool_contention", func(t *testing.T) {
		r := &coordinatorTestResolver{
			entered: make(chan struct{}, 1),
			release: make(chan struct{}),
		}

		c1, _ := makeCoordinator(db, target, r, nil)

		r2 := &coordinatorTestResolver{}
		c2, s2 := makeCoordinator(db2, target, r2, nil)

		done := make(chan error, 1)

		go func() {
			done <- resolve(c1)
		}()

		defer close(r.release)

		select {
		case <-r.entered:
		case <-ctx.Done():
			t.Fatal(ctx.Err())
		}

		if err := resolve(c2); !errors.Is(err, ErrResolutionBusy) {
			t.Fatalf("expected contention rejection: %v", err)
		}

		if r2.calls.Load() != 0 || s2.loads.Load() != 0 {
			t.Fatal("contending request reached workflow")
		}
	})

	t.Run("03_retry_after_lock_release", func(t *testing.T) {
		r := &coordinatorTestResolver{}
		c, _ := makeCoordinator(db2, target, r, nil)

		deadline := time.Now().Add(5 * time.Second)

		for {
			err := resolve(c)

			if err == nil {
				break
			}

			if !errors.Is(err, ErrResolutionBusy) ||
				time.Now().After(deadline) {
				t.Fatal(err)
			}

			time.Sleep(20 * time.Millisecond)
		}

		if r.calls.Load() != 1 {
			t.Fatal("unexpected provider calls")
		}
	})

	t.Run("04_independent_subscription", func(t *testing.T) {
		tx, err := db.BeginTx(ctx, nil)
		if err != nil {
			t.Fatal(err)
		}
		defer tx.Rollback()

		_, err = tx.ExecContext(ctx, `
            SELECT pg_advisory_xact_lock(
                hashtextextended($1::text,0)
            )
        `, "jobira:closure:subscription:"+target.SubscriptionID)

		if err != nil {
			t.Fatal(err)
		}

		other := target
		other.SubscriptionID = "sub_coordinator_independent"

		r := &coordinatorTestResolver{}
		c, _ := makeCoordinator(db2, other, r, nil)

		if _, err := c.Resolve(
			ctx, other.UserID, other.SubscriptionID,
		); err != nil {
			t.Fatal(err)
		}
	})

	t.Run("05_provider_failure_releases_lock", func(t *testing.T) {
		failure := errors.New("controlled provider failure")
		r := &coordinatorTestResolver{failure: failure}
		c, s := makeCoordinator(db, target, r, nil)

		if err := resolve(c); !errors.Is(err, failure) {
			t.Fatal(err)
		}

		if s.saves.Load() != 0 {
			t.Fatal("failed provider evidence persisted")
		}

		retry, _ := makeCoordinator(
			db2, target, &coordinatorTestResolver{}, nil,
		)

		if err := resolve(retry); err != nil {
			t.Fatal(err)
		}
	})

	t.Run("06_persistence_failure_releases_lock", func(t *testing.T) {
		failure := errors.New("controlled persistence failure")

		c, _ := makeCoordinator(
			db, target, &coordinatorTestResolver{}, failure,
		)

		if err := resolve(c); !errors.Is(err, failure) {
			t.Fatal(err)
		}

		retry, _ := makeCoordinator(
			db2, target, &coordinatorTestResolver{}, nil,
		)

		if err := resolve(retry); err != nil {
			t.Fatal(err)
		}
	})

	t.Run("07_cancelled_context", func(t *testing.T) {
		r := &coordinatorTestResolver{}
		c, s := makeCoordinator(db, target, r, nil)

		cancelled, stop := context.WithCancel(ctx)
		stop()

		_, err := c.Resolve(
			cancelled, target.UserID, target.SubscriptionID,
		)

		if !errors.Is(err, context.Canceled) ||
			r.calls.Load() != 0 || s.loads.Load() != 0 {
			t.Fatal("cancelled context was not rejected")
		}
	})

	t.Run("08_invalid_account", func(t *testing.T) {
		r := &coordinatorTestResolver{}
		c, s := makeCoordinator(db, target, r, nil)

		_, err := c.Resolve(ctx, 0, target.SubscriptionID)

		if !errors.Is(err, ErrInvalidSubscription) ||
			s.loads.Load() != 0 {
			t.Fatal("invalid account reached workflow")
		}
	})

	t.Run("09_invalid_subscription", func(t *testing.T) {
		r := &coordinatorTestResolver{}
		c, s := makeCoordinator(db, target, r, nil)

		_, err := c.Resolve(ctx, target.UserID, "invalid")

		if !errors.Is(err, ErrInvalidSubscription) ||
			s.loads.Load() != 0 {
			t.Fatal("invalid subscription reached workflow")
		}
	})

	t.Run("10_foreign_owner", func(t *testing.T) {
		r := &coordinatorTestResolver{}
		c, _ := makeCoordinator(db, target, r, nil)

		_, err := c.Resolve(
			ctx, target.UserID+1, target.SubscriptionID,
		)

		if !errors.Is(err, ErrInvalidSubscription) ||
			r.calls.Load() != 0 {
			t.Fatal("foreign owner reached provider")
		}
	})

	t.Run("11_nil_coordinator", func(t *testing.T) {
		var c *ResolutionCoordinator

		if err := resolve(c); !errors.Is(err, ErrResolutionUnavailable) {
			t.Fatal("nil coordinator did not fail closed")
		}
	})

	t.Run("12_missing_workflow", func(t *testing.T) {
		c := NewResolutionCoordinator(db, nil)

		if err := resolve(c); !errors.Is(err, ErrResolutionUnavailable) {
			t.Fatal("missing workflow did not fail closed")
		}
	})
}
