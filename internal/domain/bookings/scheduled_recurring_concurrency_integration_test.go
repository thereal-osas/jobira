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

func TestIntegration_SingleVersusRecurringConcurrentCreate(t *testing.T) {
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

	schema := fmt.Sprintf(
		"single_recurring_concurrent_%d",
		time.Now().UnixNano(),
	)

	if _, err := adminDB.ExecContext(
		ctx,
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
			t.Errorf("cleanup schema: %v", err)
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

	db.SetMaxOpenConns(5)

	_, err = db.ExecContext(ctx, `
CREATE TABLE users (
    id BIGINT PRIMARY KEY,
    account_status TEXT NOT NULL DEFAULT 'active',
    role TEXT NOT NULL DEFAULT 'client',
    account_family TEXT NOT NULL DEFAULT 'household'
);

CREATE TABLE subscription_plans (
    id BIGINT PRIMARY KEY,
    role_type TEXT NOT NULL,
    plan_type TEXT NOT NULL,
    subscription_tier TEXT NOT NULL,
    posting_included BOOLEAN NOT NULL,
    job_post_limit INTEGER NOT NULL,
    billing_interval TEXT NOT NULL DEFAULT 'monthly',
    is_active BOOLEAN NOT NULL DEFAULT TRUE
);

CREATE TABLE user_subscriptions (
    id BIGSERIAL PRIMARY KEY,
    user_id BIGINT NOT NULL REFERENCES users(id),
    plan_id BIGINT NOT NULL REFERENCES subscription_plans(id),
    status TEXT NOT NULL,
    current_period_end TIMESTAMP,
    cancel_at TIMESTAMP
);

INSERT INTO subscription_plans (
    id, role_type, plan_type, subscription_tier,
    posting_included, job_post_limit
) VALUES (
    1, 'client', 'household', 'standard', TRUE, 999
);
CREATE TABLE jobs (id BIGINT PRIMARY KEY, client_id BIGINT NOT NULL REFERENCES users(id), company_id BIGINT NULL, property_id BIGINT NULL );
CREATE TABLE applications (
    id BIGINT PRIMARY KEY,
    job_id BIGINT REFERENCES jobs(id),
    cleaner_id BIGINT REFERENCES users(id),
    talent_pool_entry_id BIGINT NULL
);
ALTER TABLE applications ADD COLUMN IF NOT EXISTS cover_message text;
ALTER TABLE applications ADD COLUMN IF NOT EXISTS proposed_rate integer;
ALTER TABLE applications ADD COLUMN IF NOT EXISTS status text;
ALTER TABLE applications ADD COLUMN IF NOT EXISTS created_at timestamp without time zone;
ALTER TABLE applications ADD COLUMN IF NOT EXISTS updated_at timestamp without time zone;
ALTER TABLE applications ADD COLUMN IF NOT EXISTS viewed_at timestamp with time zone;

CREATE TABLE job_invitations (
    id BIGINT PRIMARY KEY,
    job_id BIGINT NOT NULL REFERENCES jobs(id),
    client_id BIGINT NOT NULL REFERENCES users(id),
    cleaner_id BIGINT NOT NULL REFERENCES users(id),
    talent_pool_entry_id BIGINT NULL
);


CREATE TABLE dealflow_negotiations (
    id BIGSERIAL PRIMARY KEY,
    application_id BIGINT UNIQUE REFERENCES applications(id),
    status TEXT NOT NULL DEFAULT 'active',
    booking_id BIGINT UNIQUE
);

CREATE TABLE booking_recurring_series (
    property_id BIGINT NULL,
    id BIGSERIAL PRIMARY KEY,
    client_id BIGINT NOT NULL REFERENCES users(id),
    cleaner_id BIGINT NOT NULL REFERENCES users(id),
    job_id BIGINT NOT NULL REFERENCES jobs(id),
    application_id BIGINT REFERENCES applications(id),
    frequency VARCHAR(20) NOT NULL,
    timezone VARCHAR(100) NOT NULL,
    local_start_time TIME NOT NULL,
    duration_minutes INTEGER NOT NULL,
    starts_on DATE NOT NULL,
    ends_on DATE NOT NULL,
    status VARCHAR(20) NOT NULL DEFAULT 'active',
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE TABLE bookings (
    id BIGSERIAL PRIMARY KEY,
    job_id BIGINT NOT NULL REFERENCES jobs(id),
    property_id BIGINT NULL,
    application_id BIGINT REFERENCES applications(id),
    client_id BIGINT NOT NULL REFERENCES users(id),
    cleaner_id BIGINT NOT NULL REFERENCES users(id),
    hiring_company_id BIGINT,
    provider_company_id BIGINT,
    recurring_series_id BIGINT REFERENCES booking_recurring_series(id),
    status TEXT NOT NULL,
    scheduled_at TIMESTAMPTZ NOT NULL,
    scheduled_end_at TIMESTAMPTZ NOT NULL,
    created_at TIMESTAMP NOT NULL DEFAULT NOW(),
    updated_at TIMESTAMP NOT NULL DEFAULT NOW()
);
ALTER TABLE bookings ADD COLUMN IF NOT EXISTS completed_at timestamp without time zone;
ALTER TABLE bookings ADD COLUMN IF NOT EXISTS cancelled_at timestamp without time zone;
ALTER TABLE bookings ADD COLUMN IF NOT EXISTS cancellation_reason text;
ALTER TABLE bookings ADD COLUMN IF NOT EXISTS closed_at timestamp without time zone;
ALTER TABLE bookings ADD COLUMN IF NOT EXISTS closure_status text;
ALTER TABLE bookings ADD COLUMN IF NOT EXISTS closure_comment text;
ALTER TABLE bookings ADD COLUMN IF NOT EXISTS client_confirmed_completion boolean;
ALTER TABLE bookings ADD COLUMN IF NOT EXISTS client_would_hire_again boolean;
ALTER TABLE bookings ADD COLUMN IF NOT EXISTS client_rating integer;
ALTER TABLE bookings ADD COLUMN IF NOT EXISTS cancelled_by bigint;
ALTER TABLE bookings ADD COLUMN IF NOT EXISTS no_show_status character varying(20);
ALTER TABLE bookings ADD COLUMN IF NOT EXISTS no_show_reported_by bigint;
ALTER TABLE bookings ADD COLUMN IF NOT EXISTS no_show_reported_at timestamp with time zone;
ALTER TABLE bookings ADD COLUMN IF NOT EXISTS no_show_reason text;
ALTER TABLE bookings ADD COLUMN IF NOT EXISTS no_show_response text;
ALTER TABLE bookings ADD COLUMN IF NOT EXISTS no_show_responded_at timestamp with time zone;
ALTER TABLE bookings ADD COLUMN IF NOT EXISTS no_show_reviewed_by bigint;
ALTER TABLE bookings ADD COLUMN IF NOT EXISTS no_show_reviewed_at timestamp with time zone;
ALTER TABLE bookings ADD COLUMN IF NOT EXISTS no_show_review_note text;
ALTER TABLE bookings ADD COLUMN IF NOT EXISTS reminder_24h_sent_at timestamp with time zone;
ALTER TABLE bookings ADD COLUMN IF NOT EXISTS reminder_2h_sent_at timestamp with time zone;


INSERT INTO users (id) VALUES (10), (11), (20);
UPDATE users
SET role = 'cleaner', account_family = 'solo'
WHERE id = 20;

INSERT INTO user_subscriptions (
    user_id, plan_id, status, current_period_end
)
SELECT id, 1, 'active',
       (NOW() AT TIME ZONE 'UTC') + INTERVAL '30 days'
FROM users
WHERE id IN (10, 11);
INSERT INTO jobs (id, client_id) VALUES (30, 10), (31, 11);
`)
	if err != nil {
		t.Fatal(err)
	}

	req := CreateRecurringBookingRequest{
		Frequency:       "weekly",
		Timezone:        "Europe/London",
		LocalStartTime:  "09:00",
		DurationMinutes: 120,
		StartsOn:        "2027-03-22",
		EndsOn:          "2027-04-05",
	}

	slots, err := GenerateRecurringSchedule(req)
	if err != nil {
		t.Fatal(err)
	}

	singleRepo := NewSQLRepository(db)
	recurringRepo := NewSQLRecurringBookingRepository(db)

	startAt := slots[0].StartAt
	endAt := slots[0].EndAt

	var wg sync.WaitGroup
	start := make(chan struct{})
	results := make(chan error, 2)

	wg.Add(2)

	go func() {
		defer wg.Done()
		<-start

		booking := &Booking{
			JobID:          30,
			ClientID:       10,
			CleanerID:      20,
			Status:         "pending",
			ScheduledAt:    &startAt,
			ScheduledEndAt: &endAt,
		}

		results <- singleRepo.CreateScheduled(ctx, booking, 30)
	}()

	go func() {
		defer wg.Done()
		<-start

		_, err := recurringRepo.CreateSeriesWithBookings(
			ctx,
			CreateRecurringSeriesParams{
				ClientID:        11,
				CleanerID:       20,
				JobID:           31,
				Frequency:       req.Frequency,
				Timezone:        req.Timezone,
				LocalStartTime:  req.LocalStartTime,
				DurationMinutes: req.DurationMinutes,
				StartsOn:        req.StartsOn,
				EndsOn:          req.EndsOn,
				BufferMinutes:   30,
				Slots:           slots,
			},
		)

		results <- err
	}()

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
			t.Fatalf("unexpected result: %v", err)
		}
	}

	if successes != 1 || conflicts != 1 {
		t.Fatalf(
			"expected 1 success and 1 conflict, got %d successes and %d conflicts",
			successes, conflicts,
		)
	}

	var bookingCount, seriesCount int

	if err := db.QueryRowContext(
		ctx, "SELECT COUNT(*) FROM bookings",
	).Scan(&bookingCount); err != nil {
		t.Fatal(err)
	}

	if err := db.QueryRowContext(
		ctx, "SELECT COUNT(*) FROM booking_recurring_series",
	).Scan(&seriesCount); err != nil {
		t.Fatal(err)
	}

	if bookingCount != 1 && bookingCount != 3 {
		t.Fatalf("expected 1 or 3 bookings, got %d", bookingCount)
	}

	if bookingCount == 1 && seriesCount != 0 {
		t.Fatalf("single booking won but found %d series", seriesCount)
	}

	if bookingCount == 3 && seriesCount != 1 {
		t.Fatalf("recurring series won but found %d series", seriesCount)
	}

	// Test recurring-series buffer boundaries against an existing booking.
	if _, err := db.ExecContext(
		ctx,
		"INSERT INTO users (id, role, account_family) VALUES (22, 'cleaner', 'solo')",
	); err != nil {
		t.Fatal(err)
	}

	existingStart := time.Date(2027, 3, 22, 9, 0, 0, 0, time.UTC)
	existingEnd := existingStart.Add(2 * time.Hour)

	existing := &Booking{
		JobID:          30,
		ClientID:       10,
		CleanerID:      22,
		Status:         "pending",
		ScheduledAt:    &existingStart,
		ScheduledEndAt: &existingEnd,
	}

	if err := singleRepo.CreateScheduled(ctx, existing, 30); err != nil {
		t.Fatalf("create existing booking: %v", err)
	}

	recurringBufferCases := []struct {
		name         string
		offset       time.Duration
		wantConflict bool
	}{
		{"overlapping", time.Hour, true},
		{"inside buffer", 2*time.Hour + 15*time.Minute, true},
		{"exact boundary", 2*time.Hour + 30*time.Minute, false},
		{"outside buffer", 3 * time.Hour, false},
	}

	for _, tc := range recurringBufferCases {
		t.Run("recurring_"+tc.name, func(t *testing.T) {
			slotStart := existingStart.Add(tc.offset)
			slotEnd := slotStart.Add(2 * time.Hour)

			_, err := recurringRepo.CreateSeriesWithBookings(
				ctx,
				CreateRecurringSeriesParams{
					ClientID:        11,
					CleanerID:       22,
					JobID:           31,
					Frequency:       "weekly",
					Timezone:        "Europe/London",
					LocalStartTime:  slotStart.Format("15:04"),
					DurationMinutes: 120,
					StartsOn:        "2027-03-22",
					EndsOn:          "2027-03-22",
					BufferMinutes:   30,
					Slots: []RecurringScheduleSlot{
						{
							StartAt: slotStart,
							EndAt:   slotEnd,
						},
					},
				},
			)

			if tc.wantConflict {
				if !errors.Is(err, ErrBookingConflict) {
					t.Fatalf("expected booking conflict, got %v", err)
				}
				return
			}

			if err != nil {
				t.Fatalf("expected successful recurring booking, got %v", err)
			}

			// Remove successful series and its bookings between cases.
			if _, err := db.ExecContext(
				ctx,
				"DELETE FROM bookings WHERE cleaner_id = 22 AND recurring_series_id IS NOT NULL",
			); err != nil {
				t.Fatal(err)
			}

			if _, err := db.ExecContext(
				ctx,
				"DELETE FROM booking_recurring_series WHERE cleaner_id = 22",
			); err != nil {
				t.Fatal(err)
			}
		})
	}
	t.Logf(
		"shared lock verified: %d bookings, %d series",
		bookingCount, seriesCount,
	)

	// Verify a separate cleaner's buffer boundary using the same schema.
	if _, err := db.ExecContext(
		ctx,
		"INSERT INTO users (id) VALUES (21)",
	); err != nil {
		t.Fatal(err)
	}

	baseStart := time.Date(2027, 3, 22, 9, 0, 0, 0, time.UTC)
	baseEnd := baseStart.Add(2 * time.Hour)

	first := &Booking{
		JobID:          30,
		ClientID:       10,
		CleanerID:      21,
		Status:         "pending",
		ScheduledAt:    &baseStart,
		ScheduledEndAt: &baseEnd,
	}

	if err := singleRepo.CreateScheduled(ctx, first, 30); err != nil {
		t.Fatalf("create initial buffered booking: %v", err)
	}

	testCases := []struct {
		name         string
		start        time.Time
		wantConflict bool
	}{
		{
			name:         "overlapping",
			start:        baseStart.Add(time.Hour),
			wantConflict: true,
		},
		{
			name:         "inside buffer",
			start:        baseEnd.Add(15 * time.Minute),
			wantConflict: true,
		},
		{
			name:         "exact boundary",
			start:        baseEnd.Add(30 * time.Minute),
			wantConflict: false,
		},
		{
			name:         "outside buffer",
			start:        baseEnd.Add(time.Hour),
			wantConflict: false,
		},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			candidateEnd := tc.start.Add(2 * time.Hour)

			candidate := &Booking{
				JobID:          31,
				ClientID:       11,
				CleanerID:      21,
				Status:         "pending",
				ScheduledAt:    &tc.start,
				ScheduledEndAt: &candidateEnd,
			}

			err := singleRepo.CreateScheduled(ctx, candidate, 30)

			if tc.wantConflict {
				if !errors.Is(err, ErrBookingConflict) {
					t.Fatalf("expected booking conflict, got %v", err)
				}
				return
			}

			if err != nil {
				t.Fatalf("expected successful booking, got %v", err)
			}

			// Remove successful candidate so subsequent cases
			// are measured against the original booking only.
			if _, err := db.ExecContext(
				ctx,
				"DELETE FROM bookings WHERE id = $1",
				candidate.ID,
			); err != nil {
				t.Fatal(err)
			}
		})
	}
}
