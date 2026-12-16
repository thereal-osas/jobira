package profiles

import (
	"context"
	"database/sql"
	"fmt"
	"net/url"
	"os"
	"testing"
	"time"

	_ "github.com/lib/pq"
)

func TestSoloEarningsCalculationLive(t *testing.T) {
	dsn := os.Getenv("JOBIRA_EARNINGS_TEST_DATABASE_URL")

	parsed, err := url.Parse(dsn)

	if err != nil ||
		parsed.Hostname() != "localhost" ||
		parsed.Port() != "5433" ||
		parsed.Path != "/jobira_test" {
		t.Fatal("Unsafe acceptance database")
	}

	ctx, cancel := context.WithTimeout(
		context.Background(), 45*time.Second,
	)
	defer cancel()

	base, err := sql.Open("postgres", dsn)
	if err != nil {
		t.Fatal(err)
	}
	defer base.Close()

	var database string
	var version int
	var dirty bool

	err = base.QueryRowContext(ctx, `
        SELECT current_database(), version, dirty
        FROM schema_migrations
    `).Scan(&database, &version, &dirty)

	if err != nil ||
		database != "jobira_test" ||
		(version != 74 && version != 78) || dirty {
		t.Fatal("Unexpected database state", err)
	}

	schema := fmt.Sprintf(
		"earnings226_%d", time.Now().UnixNano(),
	)

	if _, err := base.ExecContext(
		ctx, "CREATE SCHEMA "+schema,
	); err != nil {
		t.Fatal(err)
	}

	defer func() {
		cleanupCtx, cancel := context.WithTimeout(
			context.Background(), 10*time.Second,
		)
		defer cancel()

		if _, err := base.ExecContext(
			cleanupCtx, "DROP SCHEMA "+schema+" CASCADE",
		); err != nil {
			t.Errorf("Schema cleanup failed: %v", err)
		}
	}()

	query := parsed.Query()
	query.Set("search_path", schema)
	query.Set("timezone", "UTC")
	parsed.RawQuery = query.Encode()

	db, err := sql.Open("postgres", parsed.String())
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()

	_, err = db.ExecContext(ctx, `
        CREATE TABLE users (
            id BIGINT PRIMARY KEY,
            role TEXT NOT NULL,
            account_family TEXT NOT NULL,
            account_status TEXT NOT NULL
        );

        CREATE TABLE bookings (
            id BIGINT PRIMARY KEY,
            cleaner_id BIGINT NOT NULL,
            provider_company_id BIGINT,
            status TEXT NOT NULL,
            client_confirmed_completion BOOLEAN NOT NULL,
            scheduled_at TIMESTAMPTZ,
            scheduled_end_at TIMESTAMPTZ,
            closed_at TIMESTAMP,
            completed_at TIMESTAMPTZ
        );

        CREATE TABLE booking_rate_agreements (
            id BIGINT GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
            booking_id BIGINT NOT NULL,
            version INTEGER NOT NULL,
            amount_pence BIGINT NOT NULL,
            rate_type TEXT NOT NULL,
            currency TEXT NOT NULL,
            client_approved_at TIMESTAMPTZ,
            cleaner_approved_at TIMESTAMPTZ
        );

        INSERT INTO users VALUES
            (1,'cleaner','solo','active'),
            (2,'cleaner','solo','active');

        INSERT INTO bookings VALUES
            (1,1,NULL,'closed',TRUE,
                NOW()-INTERVAL '2 days',
                NOW()-INTERVAL '2 days'+INTERVAL '2 hours',
                NOW()-INTERVAL '2 days',NOW()-INTERVAL '2 days'),

            (2,1,NULL,'closed',TRUE,
                NOW()-INTERVAL '3 days',
                NOW()-INTERVAL '3 days'+INTERVAL '150 minutes',
                NOW()-INTERVAL '3 days',NOW()-INTERVAL '3 days'),

            (3,1,NULL,'closed',TRUE,
                NOW()-INTERVAL '40 days',
                NOW()-INTERVAL '40 days'+INTERVAL '1 hour',
                NOW()-INTERVAL '40 days',NOW()-INTERVAL '40 days'),

            (4,1,NULL,'closed',TRUE,
                NOW()-INTERVAL '1 day',
                NOW()-INTERVAL '1 day'+INTERVAL '1 hour',
                NOW()-INTERVAL '1 day',NOW()-INTERVAL '1 day'),

            (5,1,NULL,'completed',FALSE,
                NOW()-INTERVAL '1 day',
                NOW()-INTERVAL '1 day'+INTERVAL '1 hour',
                NULL,NOW()-INTERVAL '1 day'),

            (6,1,NULL,'confirmed',FALSE,
                NOW()+INTERVAL '1 day',
                NOW()+INTERVAL '1 day'+INTERVAL '3 hours',
                NULL,NULL),

            (7,1,99,'closed',TRUE,
                NOW()-INTERVAL '1 day',
                NOW()-INTERVAL '1 day'+INTERVAL '2 hours',
                NOW()-INTERVAL '1 day',NOW()-INTERVAL '1 day'),

            (8,2,NULL,'closed',TRUE,
                NOW()-INTERVAL '1 day',
                NOW()-INTERVAL '1 day'+INTERVAL '2 hours',
                NOW()-INTERVAL '1 day',NOW()-INTERVAL '1 day'),

            (9,1,NULL,'cancelled',FALSE,
                NOW()+INTERVAL '2 days',
                NOW()+INTERVAL '2 days'+INTERVAL '2 hours',
                NULL,NULL);

        INSERT INTO booking_rate_agreements (
            booking_id, version, amount_pence,
            rate_type, currency,
            client_approved_at, cleaner_approved_at
        ) VALUES
            (1,1,6000,'fixed','GBP',NOW(),NOW()),
            (2,1,1500,'hourly','GBP',NOW(),NOW()),
            (3,1,2000,'fixed','GBP',NOW(),NOW()),
            (4,1,5000,'fixed','GBP',NOW(),NOW()),
            (4,2,7000,'fixed','GBP',NOW(),NULL),
            (5,1,8000,'fixed','GBP',NOW(),NOW()),
            (6,1,1600,'hourly','GBP',NOW(),NOW()),
            (7,1,9000,'fixed','GBP',NOW(),NOW()),
            (8,1,10000,'fixed','GBP',NOW(),NOW()),
            (9,1,11000,'fixed','GBP',NOW(),NOW());
    `)

	if err != nil {
		t.Fatal(err)
	}

	repo := NewPassportRepository(db)

	result, err := repo.GetSoloEarningsIntelligence(ctx, 1)
	if err != nil {
		t.Fatal(err)
	}

	tests := []struct {
		name string
		got  int64
		want int64
	}{
		{"01_fixed_value", result.AgreedFixedValuePence, 8000},
		{"02_hourly_value", result.EstimatedHourlyValuePence, 3750},
		{"03_combined_value", result.EstimatedTotalValuePence, 11750},
		{"04_last_30_days", result.EstimatedLast30DaysPence, 9750},
		{"05_completed_bookings", result.CompletedBookings, 5},
		{"06_confirmed_bookings", result.ConfirmedBookings, 4},
		{"07_scheduled_minutes", result.ScheduledCleaningMinutes, 390},
		{"08_unapproved_latest_rate", result.BookingsWithoutApprovedRate, 1},
		{"09_average_booking_value", result.AverageEstimatedBookingValuePence, 3917},
		{"10_upcoming_value", result.EstimatedUpcomingValuePence, 4800},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			if tc.got != tc.want {
				t.Fatalf("Expected %d, got %d", tc.want, tc.got)
			}
		})
	}

	if result.UpcomingBookings != 1 ||
		result.Currency != "GBP" ||
		result.PaymentReceiptVerified {
		t.Fatalf("Unexpected earnings disclosure: %+v", result)
	}
}
