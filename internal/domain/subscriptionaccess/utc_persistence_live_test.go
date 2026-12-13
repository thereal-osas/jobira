package subscriptionaccess_test

import (
	"context"
	"database/sql"
	"os"
	"testing"
	"time"

	_ "github.com/lib/pq"

	access "github.com/rodrigueghenda/jobira/internal/domain/subscriptionaccess"
	usage "github.com/rodrigueghenda/jobira/internal/domain/subscriptions/usage"
)

func newUTCVerificationDB(t *testing.T) (*sql.DB, context.Context) {
	t.Helper()

	if os.Getenv("JOBIRA_LIVE_UTC_TEST") != "1" {
		t.Skip("live UTC verification disabled")
	}

	dsn := os.Getenv("JOBIRA_TEST_DATABASE_URL")
	if dsn == "" {
		t.Fatal("JOBIRA_TEST_DATABASE_URL required")
	}

	ctx, cancel := context.WithTimeout(
		context.Background(), 30*time.Second,
	)
	t.Cleanup(cancel)

	db, err := sql.Open("postgres", dsn)
	if err != nil {
		t.Fatal(err)
	}

	t.Cleanup(func() { db.Close() })

	db.SetMaxOpenConns(1)
	db.SetMaxIdleConns(1)

	var database string

	if err := db.QueryRowContext(
		ctx, "SELECT current_database()",
	).Scan(&database); err != nil {
		t.Fatal(err)
	}

	if database != "jobira_talent_test_20261212182541" {
		t.Fatalf("unsafe test database: %s", database)
	}

	statements := []string{
		"SET TIME ZONE 'Europe/London'",
		`CREATE TEMP TABLE user_usage (
            id bigserial PRIMARY KEY,
            user_id bigint UNIQUE NOT NULL,
            application_count integer NOT NULL DEFAULT 0,
            job_post_count integer NOT NULL DEFAULT 0,
            free_application_limit integer NOT NULL DEFAULT 5,
            free_applications_used integer NOT NULL DEFAULT 0,
            free_job_post_limit integer NOT NULL DEFAULT 2,
            free_job_posts_used integer NOT NULL DEFAULT 0,
            monetisation_enabled boolean NOT NULL DEFAULT false,
            trial_started_at timestamp NOT NULL,
            trial_ends_at timestamp,
            trial_days integer NOT NULL DEFAULT 14,
            daily_application_limit integer NOT NULL DEFAULT 5,
            daily_job_post_limit integer NOT NULL DEFAULT 5,
            free_job_visibility_delay_minutes integer NOT NULL DEFAULT 20,
            created_at timestamp NOT NULL DEFAULT now(),
            updated_at timestamp NOT NULL DEFAULT now()
        )`,
		`CREATE TEMP TABLE user_daily_access (
            id bigserial PRIMARY KEY,
            user_id bigint NOT NULL,
            access_date date NOT NULL,
            applications_today integer NOT NULL DEFAULT 0,
            jobs_posted_today integer NOT NULL DEFAULT 0,
            created_at timestamp NOT NULL,
            updated_at timestamp NOT NULL,
            UNIQUE(user_id, access_date)
        )`,
	}

	for _, statement := range statements {
		if _, err := db.ExecContext(ctx, statement); err != nil {
			t.Fatal(err)
		}
	}

	previousLocal := time.Local
	time.Local = time.FixedZone("UTC+9-Test", 9*60*60)

	t.Cleanup(func() {
		time.Local = previousLocal
	})

	_, offset := time.Now().Zone()
	if offset != 9*60*60 {
		t.Fatal("non-UTC test clock was not activated")
	}

	return db, ctx
}

func assertUTCWindow(
	t *testing.T,
	actual, before, after time.Time,
) {
	t.Helper()

	if actual.Before(before.Add(-time.Second)) ||
		actual.After(after.Add(time.Second)) {
		t.Fatalf(
			"timestamp outside UTC window: got %v, expected %v to %v",
			actual, before, after,
		)
	}
}

func TestUTCPersistenceSecurityAccess(t *testing.T) {
	db, ctx := newUTCVerificationDB(t)
	repo := access.NewSQLRepository(db)

	before := time.Now().UTC()

	if err := repo.EnsureUserUsage(ctx, 1001); err != nil {
		t.Fatal(err)
	}

	after := time.Now().UTC()

	var started, created, updated time.Time

	err := db.QueryRowContext(ctx, `
        SELECT trial_started_at, created_at, updated_at
        FROM user_usage WHERE user_id = 1001
    `).Scan(&started, &created, &updated)

	if err != nil {
		t.Fatal(err)
	}

	assertUTCWindow(t, started, before, after)
	assertUTCWindow(t, created, before, after)
	assertUTCWindow(t, updated, before, after)
}

func TestUTCPersistenceSecurityLegacy(t *testing.T) {
	db, ctx := newUTCVerificationDB(t)
	repo := usage.NewSQLRepository(db)

	before := time.Now().UTC()

	if err := repo.CreateIfNotExists(ctx, 1002); err != nil {
		t.Fatal(err)
	}

	after := time.Now().UTC()

	record, err := repo.GetByUserID(ctx, 1002)
	if err != nil {
		t.Fatal(err)
	}

	assertUTCWindow(t, record.TrialStartedAt, before, after)
	assertUTCWindow(t, record.CreatedAt, before, after)
	assertUTCWindow(t, record.UpdatedAt, before, after)
}

func TestUTCPersistenceSecurityDaily(t *testing.T) {
	db, ctx := newUTCVerificationDB(t)
	repo := access.NewSQLRepository(db)

	before := time.Now().UTC()

	if err := repo.EnsureDailyAccess(ctx, 1003); err != nil {
		t.Fatal(err)
	}

	if err := repo.IncrementApplicationsToday(ctx, 1003); err != nil {
		t.Fatal(err)
	}

	if err := repo.IncrementJobsPostToday(ctx, 1003); err != nil {
		t.Fatal(err)
	}

	after := time.Now().UTC()

	var created, updated time.Time
	var applications, postings int
	var correctDate bool

	err := db.QueryRowContext(ctx, `
        SELECT created_at, updated_at,
               applications_today, jobs_posted_today,
               access_date = CURRENT_DATE
        FROM user_daily_access WHERE user_id = 1003
    `).Scan(
		&created, &updated,
		&applications, &postings, &correctDate,
	)

	if err != nil {
		t.Fatal(err)
	}

	assertUTCWindow(t, created, before, after)
	assertUTCWindow(t, updated, before, after)

	if applications != 1 || postings != 1 {
		t.Fatal("daily counter increment failed")
	}

	if !correctDate {
		t.Fatal("existing daily reset policy changed")
	}
}

func TestUTCPersistenceSecurityRepeatedInitialisation(t *testing.T) {
	db, ctx := newUTCVerificationDB(t)

	accessRepo := access.NewSQLRepository(db)
	usageRepo := usage.NewSQLRepository(db)

	original := time.Date(
		2026, 7, 15, 12, 0, 0, 0, time.UTC,
	)

	_, err := db.ExecContext(ctx, `
        INSERT INTO user_usage (
            user_id, application_count, job_post_count,
            trial_started_at, created_at, updated_at
        )
        VALUES (1004, 4, 2, $1, $1, $1)
    `, original)

	if err != nil {
		t.Fatal(err)
	}

	if err := accessRepo.EnsureUserUsage(ctx, 1004); err != nil {
		t.Fatal(err)
	}

	if err := usageRepo.CreateIfNotExists(ctx, 1004); err != nil {
		t.Fatal(err)
	}

	record, err := usageRepo.GetByUserID(ctx, 1004)
	if err != nil {
		t.Fatal(err)
	}

	if !record.TrialStartedAt.Equal(original) {
		t.Fatal("historical trial was reset")
	}

	if !record.CreatedAt.Equal(original) {
		t.Fatal("historical creation timestamp changed")
	}

	if record.ApplicationCount != 4 ||
		record.JobPostCount != 2 {
		t.Fatal("historical counters were reset")
	}

	before := time.Now().UTC()

	if err := usageRepo.IncrementApplicationCount(ctx, 1004); err != nil {
		t.Fatal(err)
	}

	if err := usageRepo.IncrementJobPostCount(ctx, 1004); err != nil {
		t.Fatal(err)
	}

	if err := usageRepo.SetMonetisationEnabled(ctx, 1004, true); err != nil {
		t.Fatal(err)
	}

	after := time.Now().UTC()

	record, err = usageRepo.GetByUserID(ctx, 1004)
	if err != nil {
		t.Fatal(err)
	}

	assertUTCWindow(t, record.UpdatedAt, before, after)

	if !record.TrialStartedAt.Equal(original) {
		t.Fatal("usage update reset historical trial")
	}

	if record.ApplicationCount != 5 ||
		record.JobPostCount != 3 ||
		!record.MonetisationEnabled {
		t.Fatal("legitimate usage update failed")
	}
}
