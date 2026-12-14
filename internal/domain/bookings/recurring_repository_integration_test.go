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

func TestIntegration_RecurringSeriesAtomicCreate(t *testing.T) {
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

	schema := fmt.Sprintf(
		"recurring_booking_test_%d",
		time.Now().UnixNano(),
	)

	_, err = adminDB.ExecContext(
		ctx,
		"CREATE SCHEMA "+pq.QuoteIdentifier(schema),
	)
	if err != nil {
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
			"DROP SCHEMA IF EXISTS "+
				pq.QuoteIdentifier(schema)+" CASCADE",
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

CREATE TABLE jobs (
    id BIGINT PRIMARY KEY,
    client_id BIGINT NOT NULL REFERENCES users(id),
    company_id BIGINT NULL,
    property_id BIGINT NULL
);

CREATE TABLE applications (
    id BIGINT PRIMARY KEY,
    job_id BIGINT,
    cleaner_id BIGINT,
    talent_pool_entry_id BIGINT NULL
);
CREATE TABLE dealflow_negotiations (
    id BIGSERIAL PRIMARY KEY,
    application_id BIGINT NOT NULL UNIQUE
        REFERENCES applications(id),
    status TEXT NOT NULL,
    booking_id BIGINT NULL
);


CREATE TABLE job_invitations (
    id BIGINT PRIMARY KEY,
    job_id BIGINT,
    cleaner_id BIGINT,
    talent_pool_entry_id BIGINT NULL
);

CREATE TABLE bookings (
    property_id BIGINT NULL,
id BIGSERIAL PRIMARY KEY,
job_id BIGINT NOT NULL REFERENCES jobs(id),
application_id BIGINT REFERENCES applications(id),
client_id BIGINT NOT NULL REFERENCES users(id),
cleaner_id BIGINT NOT NULL REFERENCES users(id),
hiring_company_id BIGINT,
status TEXT NOT NULL DEFAULT 'pending',
scheduled_at TIMESTAMPTZ,
scheduled_end_at TIMESTAMPTZ,
created_at TIMESTAMP NOT NULL DEFAULT NOW(),
updated_at TIMESTAMP NOT NULL DEFAULT NOW()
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

ALTER TABLE bookings
ADD COLUMN recurring_series_id BIGINT
REFERENCES booking_recurring_series(id);

INSERT INTO users (id) VALUES (10), (20);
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
INSERT INTO jobs (id, client_id) VALUES (30, 10);
INSERT INTO applications (id, job_id, cleaner_id) VALUES (40, 30, 20);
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

	applicationID := uint(40)

	repo := NewSQLRecurringBookingRepository(db)

	result, err := repo.CreateSeriesWithBookings(
		ctx,
		CreateRecurringSeriesParams{
			ClientID:        10,
			CleanerID:       20,
			JobID:           30,
			ApplicationID:   &applicationID,
			Frequency:       req.Frequency,
			Timezone:        req.Timezone,
			LocalStartTime:  req.LocalStartTime,
			DurationMinutes: req.DurationMinutes,
			StartsOn:        req.StartsOn,
			EndsOn:          req.EndsOn,
			Slots:           slots,
		},
	)
	if err != nil {
		t.Fatalf("create recurring series: %v", err)
	}

	if result.Series.ID == 0 {
		t.Fatal("expected recurring series ID")
	}

	if len(result.Occurrences) != 3 {
		t.Fatalf(
			"expected 3 occurrences, got %d",
			len(result.Occurrences),
		)
	}

	var count int

	err = db.QueryRowContext(
		ctx,
		`SELECT COUNT(*)
 FROM bookings
 WHERE recurring_series_id = $1
   AND status = 'pending'`,
		result.Series.ID,
	).Scan(&count)

	if err != nil {
		t.Fatal(err)
	}

	if count != 3 {
		t.Fatalf("expected 3 pending bookings, got %d", count)
	}

	var seriesCount int

	err = db.QueryRowContext(
		ctx,
		"SELECT COUNT(*) FROM booking_recurring_series",
	).Scan(&seriesCount)

	if err != nil {
		t.Fatal(err)
	}

	if seriesCount != 1 {
		t.Fatalf("expected 1 series, got %d", seriesCount)
	}
}

func TestIntegration_RecurringSeriesRollback(t *testing.T) {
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

	schema := fmt.Sprintf("recurring_rollback_%d", time.Now().UnixNano())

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

		if _, err := adminDB.ExecContext(
			cleanupCtx,
			"DROP SCHEMA IF EXISTS "+pq.QuoteIdentifier(schema)+" CASCADE",
		); err != nil {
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
CREATE TABLE jobs (
    id BIGINT PRIMARY KEY,
    client_id BIGINT NOT NULL REFERENCES users(id),
    company_id BIGINT NULL,
    property_id BIGINT NULL
);
CREATE TABLE applications (
    id BIGINT PRIMARY KEY,
    job_id BIGINT,
    cleaner_id BIGINT,
    talent_pool_entry_id BIGINT NULL
);
CREATE TABLE dealflow_negotiations (
    id BIGSERIAL PRIMARY KEY,
    application_id BIGINT NOT NULL UNIQUE
        REFERENCES applications(id),
    status TEXT NOT NULL,
    booking_id BIGINT NULL
);


CREATE TABLE job_invitations (
    id BIGINT PRIMARY KEY,
    job_id BIGINT,
    cleaner_id BIGINT,
    talent_pool_entry_id BIGINT NULL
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
    property_id BIGINT NULL,
id BIGSERIAL PRIMARY KEY,
job_id BIGINT NOT NULL REFERENCES jobs(id),
application_id BIGINT REFERENCES applications(id),
client_id BIGINT NOT NULL REFERENCES users(id),
cleaner_id BIGINT NOT NULL REFERENCES users(id),
hiring_company_id BIGINT,
recurring_series_id BIGINT REFERENCES booking_recurring_series(id),
status TEXT NOT NULL,
scheduled_at TIMESTAMPTZ NOT NULL,
scheduled_end_at TIMESTAMPTZ NOT NULL,
created_at TIMESTAMP NOT NULL DEFAULT NOW(),
updated_at TIMESTAMP NOT NULL DEFAULT NOW(),

CONSTRAINT reject_second_occurrence
CHECK (scheduled_at < '2027-03-29 00:00:00+00')
);

INSERT INTO users (id) VALUES (10), (20);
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
INSERT INTO jobs (id, client_id) VALUES (30, 10);
INSERT INTO applications (id, job_id, cleaner_id) VALUES (40, 30, 20);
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

	repo := NewSQLRecurringBookingRepository(db)

	_, err = repo.CreateSeriesWithBookings(
		ctx,
		CreateRecurringSeriesParams{
			ClientID:        10,
			CleanerID:       20,
			JobID:           30,
			Frequency:       req.Frequency,
			Timezone:        req.Timezone,
			LocalStartTime:  req.LocalStartTime,
			DurationMinutes: req.DurationMinutes,
			StartsOn:        req.StartsOn,
			EndsOn:          req.EndsOn,
			Slots:           slots,
		},
	)

	var pqErr *pq.Error

	if !errors.As(err, &pqErr) ||
		string(pqErr.Code) != "23514" ||
		pqErr.Constraint != "reject_second_occurrence" {
		t.Fatalf("expected second occurrence constraint failure, got %v", err)
	}

	var seriesCount, bookingCount int

	if err := db.QueryRowContext(
		ctx, "SELECT COUNT(*) FROM booking_recurring_series",
	).Scan(&seriesCount); err != nil {
		t.Fatal(err)
	}

	if err := db.QueryRowContext(
		ctx, "SELECT COUNT(*) FROM bookings",
	).Scan(&bookingCount); err != nil {
		t.Fatal(err)
	}

	if seriesCount != 0 || bookingCount != 0 {
		t.Fatalf(
			"rollback failed: %d series and %d bookings remain",
			seriesCount, bookingCount,
		)
	}

	t.Log("transaction rollback verified: zero series and zero bookings")
}

func TestIntegration_RecurringSeriesConcurrentCreate(t *testing.T) {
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

	schema := fmt.Sprintf("recurring_concurrent_%d", time.Now().UnixNano())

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

		if _, err := adminDB.ExecContext(
			cleanupCtx,
			"DROP SCHEMA IF EXISTS "+pq.QuoteIdentifier(schema)+" CASCADE",
		); err != nil {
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
CREATE TABLE jobs (
    id BIGINT PRIMARY KEY,
    client_id BIGINT NOT NULL REFERENCES users(id),
    company_id BIGINT NULL,
    property_id BIGINT NULL
);
CREATE TABLE applications (
    id BIGINT PRIMARY KEY,
    job_id BIGINT,
    cleaner_id BIGINT,
    talent_pool_entry_id BIGINT NULL
);
CREATE TABLE dealflow_negotiations (
    id BIGSERIAL PRIMARY KEY,
    application_id BIGINT NOT NULL UNIQUE
        REFERENCES applications(id),
    status TEXT NOT NULL,
    booking_id BIGINT NULL
);


CREATE TABLE job_invitations (
    id BIGINT PRIMARY KEY,
    job_id BIGINT,
    cleaner_id BIGINT,
    talent_pool_entry_id BIGINT NULL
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
    property_id BIGINT NULL,
id BIGSERIAL PRIMARY KEY,
job_id BIGINT NOT NULL REFERENCES jobs(id),
application_id BIGINT REFERENCES applications(id),
client_id BIGINT NOT NULL REFERENCES users(id),
cleaner_id BIGINT NOT NULL REFERENCES users(id),
hiring_company_id BIGINT,
recurring_series_id BIGINT REFERENCES booking_recurring_series(id),
status TEXT NOT NULL,
scheduled_at TIMESTAMPTZ NOT NULL,
scheduled_end_at TIMESTAMPTZ NOT NULL,
created_at TIMESTAMP NOT NULL DEFAULT NOW(),
updated_at TIMESTAMP NOT NULL DEFAULT NOW()
);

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

	repo := NewSQLRecurringBookingRepository(db)

	type result struct {
		err error
	}

	results := make(chan result, 2)
	start := make(chan struct{})

	for i := 0; i < 2; i++ {
		clientID := uint(10 + i)
		jobID := uint(30 + i)

		go func() {
			<-start

			_, err := repo.CreateSeriesWithBookings(
				ctx,
				CreateRecurringSeriesParams{
					ClientID:        clientID,
					CleanerID:       20,
					JobID:           jobID,
					Frequency:       req.Frequency,
					Timezone:        req.Timezone,
					LocalStartTime:  req.LocalStartTime,
					DurationMinutes: req.DurationMinutes,
					StartsOn:        req.StartsOn,
					EndsOn:          req.EndsOn,
					Slots:           slots,
				},
			)

			results <- result{err: err}
		}()
	}

	close(start)

	successes := 0
	conflicts := 0

	for i := 0; i < 2; i++ {
		r := <-results

		switch {
		case r.err == nil:
			successes++
		case errors.Is(r.err, ErrBookingConflict):
			conflicts++
		default:
			t.Fatalf("unexpected result: %v", r.err)
		}
	}

	if successes != 1 || conflicts != 1 {
		t.Fatalf(
			"expected 1 success and 1 conflict, got %d successes and %d conflicts",
			successes, conflicts,
		)
	}

	var seriesCount, bookingCount int

	if err := db.QueryRowContext(
		ctx, "SELECT COUNT(*) FROM booking_recurring_series",
	).Scan(&seriesCount); err != nil {
		t.Fatal(err)
	}

	if err := db.QueryRowContext(
		ctx, "SELECT COUNT(*) FROM bookings",
	).Scan(&bookingCount); err != nil {
		t.Fatal(err)
	}

	if seriesCount != 1 || bookingCount != 3 {
		t.Fatalf(
			"expected 1 series and 3 bookings, got %d series and %d bookings",
			seriesCount, bookingCount,
		)
	}

	t.Log("concurrent recurring creation verified")
}
