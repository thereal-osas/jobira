package bookings

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"os"
	"testing"
	"time"

	"github.com/lib/pq"
)

func TestIntegration_RecurringSeriesCancellation(t *testing.T) {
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
		ctx, "SELECT current_database()",
	).Scan(&databaseName); err != nil {
		t.Fatal(err)
	}
	if databaseName != "jobira_test" {
		t.Fatalf("refusing database %q", databaseName)
	}

	schema := fmt.Sprintf("recurring_cancel_%d", time.Now().UnixNano())

	if _, err := adminDB.ExecContext(
		ctx, "CREATE SCHEMA "+pq.QuoteIdentifier(schema),
	); err != nil {
		t.Fatal(err)
	}

	t.Cleanup(func() {
		cleanupCtx, done := context.WithTimeout(context.Background(), 10*time.Second)
		defer done()

		if _, err := adminDB.ExecContext(
			cleanupCtx,
			"DROP SCHEMA IF EXISTS "+pq.QuoteIdentifier(schema)+" CASCADE",
		); err != nil {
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

	_, err = db.ExecContext(ctx, `
        CREATE TABLE booking_recurring_series (
            id BIGINT PRIMARY KEY,
            client_id BIGINT NOT NULL,
            cleaner_id BIGINT NOT NULL,
            status TEXT NOT NULL,
            updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
        );

        CREATE TABLE bookings (
            id BIGINT PRIMARY KEY,
            recurring_series_id BIGINT REFERENCES booking_recurring_series(id),
            status TEXT NOT NULL,
            scheduled_at TIMESTAMPTZ,
            cancelled_at TIMESTAMPTZ,
            cancellation_reason TEXT,
            cancelled_by BIGINT,
            updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
        );

        INSERT INTO booking_recurring_series
            (id, client_id, cleaner_id, status)
        VALUES (1, 10, 20, 'active');

        INSERT INTO bookings
            (id, recurring_series_id, status, scheduled_at)
        VALUES
            (1, 1, 'pending', NOW() + INTERVAL '7 days'),
            (2, 1, 'confirmed', NOW() + INTERVAL '14 days'),
            (3, 1, 'completed', NOW() - INTERVAL '7 days'),
            (4, 1, 'in_progress', NOW() + INTERVAL '1 day'),
            (5, 1, 'cancelled', NOW() + INTERVAL '21 days'),
            (6, 1, 'pending', NOW() - INTERVAL '1 day');
    `)
	if err != nil {
		t.Fatal(err)
	}

	repo := NewSQLRecurringBookingRepository(db)

	// An unrelated user must not cancel this series.
	_, err = repo.CancelRecurringSeries(ctx, CancelRecurringSeriesParams{
		SeriesID: 1,
		UserID:   99,
		Role:     "client",
		Reason:   "unauthorised attempt",
	})
	if !errors.Is(err, ErrForbidden) {
		t.Fatalf("expected forbidden, got %v", err)
	}

	result, err := repo.CancelRecurringSeries(ctx, CancelRecurringSeriesParams{
		SeriesID: 1,
		UserID:   10,
		Role:     "client",
		Reason:   "schedule changed",
	})
	if err != nil {
		t.Fatal(err)
	}

	if result.CancelledBookings != 2 || result.Status != "cancelled" {
		t.Fatalf("unexpected result: %+v", result)
	}

	if len(result.Occurrences) != result.CancelledBookings {
		t.Fatalf(
			"occurrence count mismatch: got %d, expected %d",
			len(result.Occurrences),
			result.CancelledBookings,
		)
	}

	expectedOccurrences := map[uint]string{
		1: "pending",
		2: "confirmed",
	}

	seenOccurrences := make(map[uint]bool)

	for _, occurrence := range result.Occurrences {
		expectedStatus, exists := expectedOccurrences[occurrence.BookingID]

		if !exists {
			t.Fatalf(
				"unexpected cancelled booking ID: %d",
				occurrence.BookingID,
			)
		}

		if seenOccurrences[occurrence.BookingID] {
			t.Fatalf(
				"duplicate cancellation metadata for booking %d",
				occurrence.BookingID,
			)
		}

		if occurrence.PreviousStatus != expectedStatus {
			t.Fatalf(
				"booking %d: expected previous status %q, got %q",
				occurrence.BookingID,
				expectedStatus,
				occurrence.PreviousStatus,
			)
		}

		seenOccurrences[occurrence.BookingID] = true
	}

	for bookingID := range expectedOccurrences {
		if !seenOccurrences[bookingID] {
			t.Fatalf(
				"missing cancellation metadata for booking %d",
				bookingID,
			)
		}
	}

	expected := map[int]string{
		1: "cancelled",
		2: "cancelled",
		3: "completed",
		4: "in_progress",
		5: "cancelled",
		6: "pending",
	}

	rows, err := db.QueryContext(ctx,
		"SELECT id, status FROM bookings ORDER BY id",
	)
	if err != nil {
		t.Fatal(err)
	}

	for rows.Next() {
		var id int
		var status string

		if err := rows.Scan(&id, &status); err != nil {
			rows.Close()
			t.Fatal(err)
		}

		if status != expected[id] {
			rows.Close()
			t.Fatalf("booking %d: expected %s, got %s", id, expected[id], status)
		}
	}
	if err := rows.Err(); err != nil {
		rows.Close()
		t.Fatal(err)
	}
	rows.Close()

	var reason string
	var cancelledBy int
	var cancelledAt sql.NullTime

	if err := db.QueryRowContext(ctx, `
        SELECT cancellation_reason, cancelled_by, cancelled_at
        FROM bookings WHERE id = 1
    `).Scan(&reason, &cancelledBy, &cancelledAt); err != nil {
		t.Fatal(err)
	}

	if reason != "schedule changed" || cancelledBy != 10 || !cancelledAt.Valid {
		t.Fatalf("incorrect cancellation audit: reason=%q actor=%d timestamp=%v",
			reason, cancelledBy, cancelledAt.Valid)
	}

	_, err = repo.CancelRecurringSeries(ctx, CancelRecurringSeriesParams{
		SeriesID: 1,
		UserID:   10,
		Role:     "client",
		Reason:   "duplicate cancellation",
	})
	if !errors.Is(err, ErrBookingConflict) {
		t.Fatalf("expected duplicate cancellation conflict, got %v", err)
	}
}

func TestIntegration_RecurringSeriesCancellationPermissions(t *testing.T) {
	for _, tc := range []struct {
		name   string
		userID uint
		role   string
	}{
		{"cleaner", 20, "cleaner"},
		{"admin", 99, "admin"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			db, ctx := setupRecurringCancellationTestDB(t)

			repo := NewSQLRecurringBookingRepository(db)

			result, err := repo.CancelRecurringSeries(
				ctx,
				CancelRecurringSeriesParams{
					SeriesID: 1,
					UserID:   tc.userID,
					Role:     tc.role,
					Reason:   "schedule changed",
				},
			)
			if err != nil {
				t.Fatal(err)
			}

			if result.CancelledBookings != 2 {
				t.Fatalf(
					"expected 2 cancellations, got %d",
					result.CancelledBookings,
				)
			}
		})
	}
}

func TestIntegration_RecurringSeriesCancellationRollback(t *testing.T) {
	db, ctx := setupRecurringCancellationTestDB(t)

	// Deliberately reject the final series-status update.
	// The booking updates must roll back with the transaction.
	_, err := db.ExecContext(ctx, `
        CREATE FUNCTION reject_recurring_series_cancellation()
        RETURNS trigger AS $$
        BEGIN
            IF NEW.status = 'cancelled' THEN
                RAISE EXCEPTION 'forced recurring cancellation failure';
            END IF;
            RETURN NEW;
        END;
        $$ LANGUAGE plpgsql;

        CREATE TRIGGER reject_recurring_series_cancellation_trigger
        BEFORE UPDATE ON booking_recurring_series
        FOR EACH ROW
        EXECUTE FUNCTION reject_recurring_series_cancellation();
    `)
	if err != nil {
		t.Fatal(err)
	}

	repo := NewSQLRecurringBookingRepository(db)

	_, err = repo.CancelRecurringSeries(
		ctx,
		CancelRecurringSeriesParams{
			SeriesID: 1,
			UserID:   10,
			Role:     "client",
			Reason:   "schedule changed",
		},
	)

	if err == nil {
		t.Fatal("expected forced PostgreSQL failure")
	}

	var seriesStatus string

	if err := db.QueryRowContext(ctx, `
        SELECT status
        FROM booking_recurring_series
        WHERE id = 1
    `).Scan(&seriesStatus); err != nil {
		t.Fatal(err)
	}

	if seriesStatus != "active" {
		t.Fatalf(
			"expected active series after rollback, got %q",
			seriesStatus,
		)
	}

	var pendingCount, confirmedCount, cancelledCount int

	if err := db.QueryRowContext(ctx, `
        SELECT
            COUNT(*) FILTER (WHERE status = 'pending'),
            COUNT(*) FILTER (WHERE status = 'confirmed'),
            COUNT(*) FILTER (
                WHERE status = 'cancelled'
                AND cancellation_reason = 'schedule changed'
            )
        FROM bookings
        WHERE recurring_series_id = 1
    `).Scan(
		&pendingCount,
		&confirmedCount,
		&cancelledCount,
	); err != nil {
		t.Fatal(err)
	}

	if pendingCount != 2 ||
		confirmedCount != 1 ||
		cancelledCount != 0 {
		t.Fatalf(
			"rollback failed: pending=%d confirmed=%d newly_cancelled=%d",
			pendingCount,
			confirmedCount,
			cancelledCount,
		)
	}

	t.Log("atomic rollback verified: series and bookings unchanged")
}
