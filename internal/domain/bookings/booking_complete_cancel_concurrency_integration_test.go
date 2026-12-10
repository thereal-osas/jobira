package bookings

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"os"
	"sync"
	"testing"
	"time"

	"github.com/lib/pq"
)

func TestIntegration_ConcurrentCompleteAndCancel(t *testing.T) {
	dsn := os.Getenv("JOBIRA_TEST_DATABASE_URL")
	if dsn == "" {
		t.Skip("JOBIRA_TEST_DATABASE_URL not configured")
	}

	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()

	adminDB, err := sql.Open("postgres", dsn)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = adminDB.Close() })

	var databaseName string
	if err := adminDB.QueryRowContext(ctx,
		"SELECT current_database()",
	).Scan(&databaseName); err != nil {
		t.Fatal(err)
	}

	if databaseName != "jobira_test" {
		t.Fatalf("refusing database %q", databaseName)
	}

	schema := fmt.Sprintf("booking_race_%d", time.Now().UnixNano())

	if _, err := adminDB.ExecContext(ctx,
		"CREATE SCHEMA "+pq.QuoteIdentifier(schema),
	); err != nil {
		t.Fatal(err)
	}

	t.Cleanup(func() {
		cleanupCtx, cleanupCancel := context.WithTimeout(
			context.Background(), 10*time.Second,
		)
		defer cleanupCancel()

		_, err := adminDB.ExecContext(
			cleanupCtx,
			"DROP SCHEMA IF EXISTS "+pq.QuoteIdentifier(schema)+" CASCADE",
		)
		if err != nil {
			t.Errorf("schema cleanup: %v", err)
		}
	})

	testDSN, err := pq.ParseURL(dsn)
	if err != nil {
		testDSN = dsn
	}
	testDSN += " search_path=" + schema

	db, err := sql.Open("postgres", testDSN)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()

	db.SetMaxOpenConns(4)

	_, err = db.ExecContext(ctx, `
        CREATE TABLE bookings (
            id BIGINT PRIMARY KEY,
            status TEXT NOT NULL,
            completed_at TIMESTAMPTZ,
            cancelled_at TIMESTAMPTZ,
            cancellation_reason TEXT,
            cancelled_by BIGINT,
            updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
        );

        INSERT INTO bookings (id, status)
        VALUES (1, 'in_progress');
    `)
	if err != nil {
		t.Fatal(err)
	}

	repo := NewSQLRepository(db)

	start := make(chan struct{})
	results := make(chan error, 2)

	var wg sync.WaitGroup

	operations := []func() error{
		func() error {
			return repo.Complete(ctx, 1, "completed")
		},
		func() error {
			return repo.Cancel(ctx, 1, 5, "client unavailable")
		},
	}

	for _, operation := range operations {
		wg.Add(1)

		go func(run func() error) {
			defer wg.Done()
			<-start
			results <- run()
		}(operation)
	}

	close(start)
	wg.Wait()
	close(results)

	successes := 0
	conflicts := 0

	for err := range results {
		switch {
		case err == nil:
			successes++
		case errors.Is(err, ErrBookingConflict):
			conflicts++
		default:
			t.Errorf("unexpected error: %v", err)
		}
	}

	if successes != 1 || conflicts != 1 {
		t.Fatalf(
			"expected one success and one conflict, got successes=%d conflicts=%d",
			successes, conflicts,
		)
	}

	var finalStatus string

	if err := db.QueryRowContext(ctx,
		"SELECT status FROM bookings WHERE id = 1",
	).Scan(&finalStatus); err != nil {
		t.Fatal(err)
	}

	if finalStatus != "completed" && finalStatus != "cancelled" {
		t.Fatalf("unexpected final status %q", finalStatus)
	}

	var completedAt, cancelledAt sql.NullTime

	if err := db.QueryRowContext(ctx, `
        SELECT completed_at, cancelled_at
        FROM bookings
        WHERE id = 1
    `).Scan(&completedAt, &cancelledAt); err != nil {
		t.Fatal(err)
	}

	if finalStatus == "completed" && (!completedAt.Valid || cancelledAt.Valid) {
		t.Fatal("completed booking has inconsistent timestamps")
	}

	if finalStatus == "cancelled" && (!cancelledAt.Valid || completedAt.Valid) {
		t.Fatal("cancelled booking has inconsistent timestamps")
	}
}
