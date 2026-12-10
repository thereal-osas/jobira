package bookings

import (
	"context"
	"database/sql"
	"fmt"
	"os"
	"testing"
	"time"

	"github.com/lib/pq"
)

func setupRecurringCancellationTestDB(t *testing.T) (*sql.DB, context.Context) {
	t.Helper()

	dsn := os.Getenv("JOBIRA_TEST_DATABASE_URL")
	if dsn == "" {
		t.Skip("JOBIRA_TEST_DATABASE_URL not configured")
	}

	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	t.Cleanup(cancel)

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

	schema := fmt.Sprintf(
		"recurring_cancel_permissions_%d",
		time.Now().UnixNano(),
	)

	if _, err := adminDB.ExecContext(
		ctx,
		"CREATE SCHEMA "+pq.QuoteIdentifier(schema),
	); err != nil {
		t.Fatal(err)
	}

	t.Cleanup(func() {
		cleanupCtx, done := context.WithTimeout(
			context.Background(),
			10*time.Second,
		)
		defer done()

		if _, err := adminDB.ExecContext(
			cleanupCtx,
			"DROP SCHEMA IF EXISTS "+
				pq.QuoteIdentifier(schema)+" CASCADE",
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
	t.Cleanup(func() { _ = db.Close() })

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
recurring_series_id BIGINT
REFERENCES booking_recurring_series(id),
status TEXT NOT NULL,
scheduled_at TIMESTAMPTZ,
completed_at TIMESTAMPTZ,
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

	return db, ctx
}
