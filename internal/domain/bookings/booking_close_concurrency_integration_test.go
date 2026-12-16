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

func TestIntegration_ConcurrentBookingClose(t *testing.T) {
	dsn := os.Getenv("JOBIRA_TEST_DATABASE_URL")
	if dsn == "" {
		t.Skip("JOBIRA_TEST_DATABASE_URL not configured")
	}

	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()

	adminDB, err := sql.Open("postgres", dsn)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = adminDB.Close() })

	var databaseName string
	if err := adminDB.QueryRowContext(
		ctx,
		"SELECT current_database()",
	).Scan(&databaseName); err != nil {
		t.Fatal(err)
	}

	if databaseName != "jobira_test" {
		t.Fatalf("refusing database %q", databaseName)
	}

	schema := fmt.Sprintf("booking_close_race_%d", time.Now().UnixNano())

	if _, err := adminDB.ExecContext(
		ctx,
		"CREATE SCHEMA "+pq.QuoteIdentifier(schema),
	); err != nil {
		t.Fatal(err)
	}

	t.Cleanup(func() {
		cleanupCtx, cleanupCancel := context.WithTimeout(
			context.Background(),
			10*time.Second,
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
cleaner_id BIGINT NOT NULL,
provider_company_id BIGINT,
status TEXT NOT NULL,
closure_status TEXT,
client_confirmed_completion BOOLEAN,
client_rating INTEGER,
client_would_hire_again BOOLEAN,
closure_comment TEXT,
closed_at TIMESTAMPTZ,
updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE TABLE reviews (
id BIGSERIAL PRIMARY KEY,
booking_id BIGINT NOT NULL,
job_id BIGINT NOT NULL,
cleaner_id BIGINT NOT NULL,
client_id BIGINT NOT NULL,
rating INTEGER NOT NULL,
comment TEXT,
created_at TIMESTAMPTZ,
updated_at TIMESTAMPTZ
);

CREATE TABLE booking_status_history (
id BIGSERIAL PRIMARY KEY,
booking_id BIGINT NOT NULL,
changed_by BIGINT NOT NULL,
from_status TEXT,
to_status TEXT,
note TEXT,
created_at TIMESTAMPTZ
);

CREATE TABLE notifications (
id BIGSERIAL PRIMARY KEY,
user_id BIGINT NOT NULL,
title TEXT,
message TEXT,
type TEXT,
is_read BOOLEAN,
created_at TIMESTAMPTZ,
updated_at TIMESTAMPTZ
);

-- Closing a booking also awards lifetime XP in the same transaction.
CREATE TABLE repeat_booking_requests (
id BIGSERIAL PRIMARY KEY,
new_booking_id BIGINT
);

CREATE TABLE xp_ledger (LIKE public.xp_ledger INCLUDING ALL);
CREATE TABLE xp_balances (LIKE public.xp_balances INCLUDING ALL);

INSERT INTO bookings (id, cleaner_id, status)
VALUES (1, 8, 'completed');
`)
	if err != nil {
		t.Fatal(err)
	}

	repo := NewSQLRepository(db)

	input := CloseBookingTransaction{
		BookingID:           1,
		JobID:               7,
		ClientID:            5,
		CleanerID:           8,
		Rating:              5,
		WouldHireAgain:      true,
		Comment:             "Excellent cleaner",
		ChangedBy:           5,
		PreviousStatus:      "completed",
		NotificationTitle:   "Booking closed",
		NotificationMessage: "The client confirmed completion.",
	}

	start := make(chan struct{})
	results := make(chan error, 2)

	var wg sync.WaitGroup

	for i := 0; i < 2; i++ {
		wg.Add(1)

		go func() {
			defer wg.Done()
			<-start
			results <- repo.CloseWithTransaction(ctx, input)
		}()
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
			t.Errorf("unexpected closure error: %v", err)
		}
	}

	if successes != 1 || conflicts != 1 {
		t.Fatalf(
			"expected one success and one conflict, got successes=%d conflicts=%d",
			successes,
			conflicts,
		)
	}

	var status string
	if err := db.QueryRowContext(
		ctx,
		"SELECT status FROM bookings WHERE id = 1",
	).Scan(&status); err != nil {
		t.Fatal(err)
	}

	if status != "closed" {
		t.Fatalf("expected closed booking, got %q", status)
	}

	var reviewCount int
	if err := db.QueryRowContext(
		ctx,
		"SELECT COUNT(*) FROM reviews WHERE booking_id = 1",
	).Scan(&reviewCount); err != nil {
		t.Fatal(err)
	}

	if reviewCount != 1 {
		t.Fatalf("expected exactly one review, got %d", reviewCount)
	}

	var timelineCount int
	if err := db.QueryRowContext(
		ctx,
		"SELECT COUNT(*) FROM booking_status_history WHERE booking_id = 1",
	).Scan(&timelineCount); err != nil {
		t.Fatal(err)
	}

	if timelineCount != 1 {
		t.Fatalf("expected exactly one timeline event, got %d", timelineCount)
	}
}
