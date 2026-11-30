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

func TestIntegration_RecurringPropertyForeignKeyLifecycle(t *testing.T) {
	dsn := os.Getenv("JOBIRA_TEST_DATABASE_URL")
	if dsn == "" {
		t.Fatal("JOBIRA_TEST_DATABASE_URL is required")
	}

	ctx, cancel := context.WithTimeout(
		context.Background(),
		60*time.Second,
	)
	defer cancel()

	adminDB, err := sql.Open("postgres", dsn)
	if err != nil {
		t.Fatal(err)
	}
	defer adminDB.Close()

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
		"property_fk_recovery_%d",
		time.Now().UnixNano(),
	)

	if _, err := adminDB.ExecContext(
		ctx,
		"CREATE SCHEMA "+pq.QuoteIdentifier(schema),
	); err != nil {
		t.Fatal(err)
	}

	defer func() {
		cleanupCtx, cleanupCancel := context.WithTimeout(
			context.Background(),
			10*time.Second,
		)
		defer cleanupCancel()

		if _, err := adminDB.ExecContext(
			cleanupCtx,
			"DROP SCHEMA "+
				pq.QuoteIdentifier(schema)+" CASCADE",
		); err != nil {
			t.Errorf("schema cleanup failed: %v", err)
		}
	}()

	testDSN, err := pq.ParseURL(dsn)
	if err != nil {
		t.Fatal(err)
	}

	testDSN += " search_path=" + schema

	db, err := sql.Open("postgres", testDSN)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()

	_, err = db.ExecContext(ctx, `
        CREATE TABLE property_profiles (
            id BIGINT PRIMARY KEY,
            is_active BOOLEAN NOT NULL DEFAULT TRUE
        );

        CREATE TABLE jobs (
            id BIGINT PRIMARY KEY,
            property_id BIGINT REFERENCES property_profiles(id)
                ON DELETE SET NULL,
            client_id BIGINT NOT NULL
        );

        CREATE TABLE booking_recurring_series (
            id BIGINT PRIMARY KEY,
            property_id BIGINT REFERENCES property_profiles(id)
                ON DELETE SET NULL,
            job_id BIGINT NOT NULL REFERENCES jobs(id),
            client_id BIGINT NOT NULL,
            cleaner_id BIGINT NOT NULL,
            status TEXT NOT NULL
        );

        CREATE TABLE bookings (
            id BIGINT PRIMARY KEY,
            property_id BIGINT REFERENCES property_profiles(id)
                ON DELETE SET NULL,
            job_id BIGINT NOT NULL REFERENCES jobs(id),
            recurring_series_id BIGINT
                REFERENCES booking_recurring_series(id),
            client_id BIGINT NOT NULL,
            cleaner_id BIGINT NOT NULL,
            hiring_company_id BIGINT,
            status TEXT NOT NULL
        );

        INSERT INTO property_profiles (id)
        VALUES (50), (51);

        INSERT INTO jobs (id, property_id, client_id)
        VALUES
            (30, 50, 10),
            (31, 51, 10),
            (32, NULL, 10);

        INSERT INTO booking_recurring_series
            (id, property_id, job_id, client_id, cleaner_id, status)
        VALUES
            (100, 50, 30, 10, 20, 'cancelled'),
            (101, 51, 31, 10, 20, 'active'),
            (102, NULL, 32, 10, 20, 'active');

        INSERT INTO bookings
            (id, property_id, job_id, recurring_series_id,
             client_id, cleaner_id, hiring_company_id, status)
        VALUES
            (200, 50, 30, 100, 10, 20, 40, 'completed'),
            (201, 50, 30, 100, 10, 20, 40, 'cancelled'),
            (202, 51, 31, 101, 10, 20, NULL, 'pending'),
            (203, NULL, 32, 102, 10, 20, NULL, 'pending');
    `)

	if err != nil {
		t.Fatal(err)
	}

	assertProperty := func(
		t *testing.T,
		table string,
		id int64,
		expected sql.NullInt64,
	) {
		t.Helper()

		var actual sql.NullInt64

		query := "SELECT property_id FROM " +
			pq.QuoteIdentifier(table) + " WHERE id = $1"

		if err := db.QueryRowContext(
			ctx,
			query,
			id,
		).Scan(&actual); err != nil {
			t.Fatal(err)
		}

		if actual != expected {
			t.Fatalf(
				"%s %d: expected %+v, got %+v",
				table,
				id,
				expected,
				actual,
			)
		}
	}

	property := sql.NullInt64{Int64: 50, Valid: true}
	unrelated := sql.NullInt64{Int64: 51, Valid: true}
	absent := sql.NullInt64{}

	if _, err := db.ExecContext(ctx, `
        UPDATE property_profiles
        SET is_active = FALSE
        WHERE id = 50
    `); err != nil {
		t.Fatal(err)
	}

	t.Run("deactivation_preserves_job", func(t *testing.T) {
		assertProperty(t, "jobs", 30, property)
	})

	t.Run("deactivation_preserves_series", func(t *testing.T) {
		assertProperty(
			t,
			"booking_recurring_series",
			100,
			property,
		)
	})

	t.Run("deactivation_preserves_appointments", func(t *testing.T) {
		assertProperty(t, "bookings", 200, property)
		assertProperty(t, "bookings", 201, property)
	})

	if _, err := db.ExecContext(ctx, `
        DELETE FROM property_profiles WHERE id = 50
    `); err != nil {
		t.Fatal(err)
	}

	t.Run("deletion_nullifies_job_only", func(t *testing.T) {
		assertProperty(t, "jobs", 30, absent)
		assertProperty(t, "jobs", 31, unrelated)
		assertProperty(t, "jobs", 32, absent)

		var clientID int64

		if err := db.QueryRowContext(
			ctx,
			"SELECT client_id FROM jobs WHERE id = 30",
		).Scan(&clientID); err != nil {
			t.Fatal(err)
		}

		if clientID != 10 {
			t.Fatal("job ownership changed")
		}
	})

	t.Run("deletion_preserves_series_history", func(t *testing.T) {
		assertProperty(
			t,
			"booking_recurring_series",
			100,
			absent,
		)

		assertProperty(
			t,
			"booking_recurring_series",
			101,
			unrelated,
		)

		assertProperty(
			t,
			"booking_recurring_series",
			102,
			absent,
		)

		var jobID, clientID, cleanerID int64
		var status string

		if err := db.QueryRowContext(
			ctx,
			`SELECT job_id, client_id, cleaner_id, status
             FROM booking_recurring_series
             WHERE id = 100`,
		).Scan(
			&jobID,
			&clientID,
			&cleanerID,
			&status,
		); err != nil {
			t.Fatal(err)
		}

		if jobID != 30 ||
			clientID != 10 ||
			cleanerID != 20 ||
			status != "cancelled" {
			t.Fatal("series history changed")
		}
	})

	t.Run("deletion_preserves_appointment_history", func(t *testing.T) {
		assertProperty(t, "bookings", 200, absent)
		assertProperty(t, "bookings", 201, absent)
		assertProperty(t, "bookings", 202, unrelated)
		assertProperty(t, "bookings", 203, absent)

		expected := map[int64]string{
			200: "completed",
			201: "cancelled",
		}

		for id, expectedStatus := range expected {
			var jobID, seriesID, clientID, cleanerID int64
			var companyID sql.NullInt64
			var status string

			if err := db.QueryRowContext(
				ctx,
				`SELECT job_id, recurring_series_id,
                        client_id, cleaner_id,
                        hiring_company_id, status
                 FROM bookings
                 WHERE id = $1`,
				id,
			).Scan(
				&jobID,
				&seriesID,
				&clientID,
				&cleanerID,
				&companyID,
				&status,
			); err != nil {
				t.Fatal(err)
			}

			if jobID != 30 ||
				seriesID != 100 ||
				clientID != 10 ||
				cleanerID != 20 ||
				!companyID.Valid ||
				companyID.Int64 != 40 ||
				status != expectedStatus {
				t.Fatal("appointment history changed")
			}
		}
	})

	t.Log("PROPERTY FOREIGN KEY LIFECYCLE VERIFIED")
}
