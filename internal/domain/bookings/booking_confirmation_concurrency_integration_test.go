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

func TestIntegration_ConcurrentBookingConfirmation(t *testing.T) {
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
	if err := adminDB.QueryRowContext(
		ctx, "SELECT current_database()",
	).Scan(&databaseName); err != nil {
		t.Fatal(err)
	}
	if databaseName != "jobira_test" {
		t.Fatalf("refusing database %q", databaseName)
	}

	schema := fmt.Sprintf("booking_concurrency_%d", time.Now().UnixNano())

	if _, err := adminDB.ExecContext(
		ctx, "CREATE SCHEMA "+pq.QuoteIdentifier(schema),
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

	db.SetMaxOpenConns(6)

	_, err = db.ExecContext(ctx, `
CREATE TABLE users (
    id BIGINT PRIMARY KEY
);

CREATE TABLE availability_settings (
    cleaner_id BIGINT PRIMARY KEY REFERENCES users(id),
    buffer_minutes INTEGER NOT NULL DEFAULT 30
);

CREATE TABLE bookings (
    id BIGINT PRIMARY KEY,
    client_id BIGINT NOT NULL,
    cleaner_id BIGINT NOT NULL REFERENCES users(id),
    status TEXT NOT NULL DEFAULT 'pending',
    scheduled_at TIMESTAMPTZ,
    scheduled_end_at TIMESTAMPTZ,
    provider_company_id BIGINT,
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE TABLE booking_rate_agreements (
    booking_id BIGINT PRIMARY KEY REFERENCES bookings(id),
    client_approved_at TIMESTAMPTZ,
    cleaner_approved_at TIMESTAMPTZ
);

INSERT INTO users (id) VALUES (20);

INSERT INTO bookings (
    id, client_id, cleaner_id, status,
    scheduled_at, scheduled_end_at
) VALUES
    (1, 10, 20, 'pending',
     '2027-04-10 10:00:00+00', '2027-04-10 12:00:00+00'),
    (2, 11, 20, 'pending',
     '2027-04-10 11:00:00+00', '2027-04-10 13:00:00+00');

INSERT INTO booking_rate_agreements (
    booking_id, client_approved_at, cleaner_approved_at
) VALUES
    (1, NOW(), NOW()),
    (2, NOW(), NOW());
`)
	if err != nil {
		t.Fatal(err)
	}

	repo := NewSQLRepository(db)

	start := make(chan struct{})
	results := make(chan error, 2)

	var wg sync.WaitGroup
	for _, bookingID := range []uint{1, 2} {
		wg.Add(1)
		go func(id uint) {
			defer wg.Done()
			<-start
			results <- repo.ConfirmWithProvider(ctx, id, nil)
		}(bookingID)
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
			t.Errorf("unexpected confirmation error: %v", err)
		}
	}

	if successes != 1 || conflicts != 1 {
		t.Fatalf(
			"expected one success and one conflict, got successes=%d conflicts=%d",
			successes, conflicts,
		)
	}

	var confirmed, pending int

	err = db.QueryRowContext(ctx, `
        SELECT
            COUNT(*) FILTER (WHERE status = 'confirmed'),
            COUNT(*) FILTER (WHERE status = 'pending')
        FROM bookings
    `).Scan(&confirmed, &pending)
	if err != nil {
		t.Fatal(err)
	}

	if confirmed != 1 || pending != 1 {
		t.Fatalf(
			"incorrect final booking states: confirmed=%d pending=%d",
			confirmed, pending,
		)
	}

	// booking buffer integration scenarios
	_, err = db.ExecContext(ctx, `
        INSERT INTO users (id) VALUES (21)
    `)
	if err != nil {
		t.Fatal(err)
	}

	scenarios := []struct {
		name          string
		secondStart   string
		secondEnd     string
		bufferMinutes int
		secondCleaner int
		wantConflict  bool
	}{
		{
			name:          "15 minute gap rejected by default buffer",
			secondStart:   "2027-04-10 12:15:00+00",
			secondEnd:     "2027-04-10 14:15:00+00",
			bufferMinutes: 30,
			secondCleaner: 20,
			wantConflict:  true,
		},
		{
			name:          "exactly 30 minute gap allowed",
			secondStart:   "2027-04-10 12:30:00+00",
			secondEnd:     "2027-04-10 14:30:00+00",
			bufferMinutes: 30,
			secondCleaner: 20,
			wantConflict:  false,
		},
		{
			name:          "45 minute custom buffer rejects 30 minute gap",
			secondStart:   "2027-04-10 12:30:00+00",
			secondEnd:     "2027-04-10 14:30:00+00",
			bufferMinutes: 45,
			secondCleaner: 20,
			wantConflict:  true,
		},
		{
			name:          "different cleaners may overlap",
			secondStart:   "2027-04-10 10:00:00+00",
			secondEnd:     "2027-04-10 12:00:00+00",
			bufferMinutes: 30,
			secondCleaner: 21,
			wantConflict:  false,
		},
	}

	for _, scenario := range scenarios {
		t.Run(scenario.name, func(t *testing.T) {
			_, err := db.ExecContext(ctx, `
                UPDATE bookings
                SET status = 'pending',
                    cleaner_id = CASE WHEN id = 1 THEN 20 ELSE $1 END,
                    scheduled_at = CASE
                        WHEN id = 1 THEN '2027-04-10 10:00:00+00'::timestamptz
                        ELSE $2::timestamptz
                    END,
                    scheduled_end_at = CASE
                        WHEN id = 1 THEN '2027-04-10 12:00:00+00'::timestamptz
                        ELSE $3::timestamptz
                    END
                WHERE id IN (1, 2)
            `, scenario.secondCleaner, scenario.secondStart, scenario.secondEnd)
			if err != nil {
				t.Fatal(err)
			}

			_, err = db.ExecContext(ctx, `
                INSERT INTO availability_settings (
                    cleaner_id, buffer_minutes
                ) VALUES (20, $1)
                ON CONFLICT (cleaner_id)
                DO UPDATE SET buffer_minutes = EXCLUDED.buffer_minutes
            `, scenario.bufferMinutes)
			if err != nil {
				t.Fatal(err)
			}

			if err := repo.ConfirmWithProvider(ctx, 1, nil); err != nil {
				t.Fatalf("first confirmation failed: %v", err)
			}

			err = repo.ConfirmWithProvider(ctx, 2, nil)

			if scenario.wantConflict {
				if !errors.Is(err, ErrBookingConflict) {
					t.Fatalf("expected booking conflict, got %v", err)
				}
			} else if err != nil {
				t.Fatalf("expected successful confirmation, got %v", err)
			}

			var firstStatus, secondStatus string

			err = db.QueryRowContext(ctx, `
                SELECT status FROM bookings WHERE id = 1
            `).Scan(&firstStatus)
			if err != nil {
				t.Fatal(err)
			}

			err = db.QueryRowContext(ctx, `
                SELECT status FROM bookings WHERE id = 2
            `).Scan(&secondStatus)
			if err != nil {
				t.Fatal(err)
			}

			expectedSecond := "confirmed"
			if scenario.wantConflict {
				expectedSecond = "pending"
			}

			if firstStatus != "confirmed" ||
				secondStatus != expectedSecond {
				t.Fatalf(
					"unexpected booking states: first=%s second=%s",
					firstStatus, secondStatus,
				)
			}
		})
	}
}
