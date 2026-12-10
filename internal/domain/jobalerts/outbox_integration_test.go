package jobalerts

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"os"
	"testing"
	"time"

	_ "github.com/lib/pq"
)

func TestIntegration_JobAlertOutboxLifecycle(t *testing.T) {
	dsn := os.Getenv("JOBIRA_TEST_DATABASE_URL")
	if dsn == "" {
		t.Skip("JOBIRA_TEST_DATABASE_URL not configured")
	}

	db, err := sql.Open("postgres", dsn)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = db.Close() })

	ctx := context.Background()

	var databaseName string
	if err := db.QueryRowContext(ctx,
		"SELECT current_database()",
	).Scan(&databaseName); err != nil {
		t.Fatal(err)
	}
	if databaseName != "jobira_test" {
		t.Fatalf("refusing database %q", databaseName)
	}

	// A unique user and job keep this test independent of existing data.
	// Deleting the user cascades to its job and outbox event.
	var userID uint
	email := fmt.Sprintf(
		"job-radar-outbox-%d@example.test",
		time.Now().UnixNano(),
	)

	err = db.QueryRowContext(ctx, `
INSERT INTO users (
full_name, email, password_hash, role
)
VALUES ('Job Radar Outbox Test', $1, 'test-only', 'user')
RETURNING id
`, email).Scan(&userID)
	if err != nil {
		t.Fatal(err)
	}

	t.Cleanup(func() {
		_, cleanupErr := db.ExecContext(
			context.Background(),
			"DELETE FROM users WHERE id = $1",
			userID,
		)
		if cleanupErr != nil {
			t.Errorf("cleanup test user: %v", cleanupErr)
		}
	})

	var jobID uint
	err = db.QueryRowContext(ctx, `
INSERT INTO jobs (
client_id, title, description, location,
job_type, budget, status
)
VALUES (
$1, 'Job Radar Outbox Test',
'Isolated PostgreSQL integration fixture',
'London', 'domestic', 50, 'pending_payment'
)
RETURNING id
`, userID).Scan(&jobID)
	if err != nil {
		t.Fatal(err)
	}

	var count int
	err = db.QueryRowContext(ctx, `
SELECT COUNT(*)
FROM job_alert_outbox
WHERE job_id = $1
`, jobID).Scan(&count)
	if err != nil {
		t.Fatal(err)
	}
	if count != 0 {
		t.Fatalf("pending_payment created %d events", count)
	}

	// Publishing the PAYG job must enqueue exactly one event.
	_, err = db.ExecContext(ctx, `
UPDATE jobs SET status = 'open' WHERE id = $1
`, jobID)
	if err != nil {
		t.Fatal(err)
	}

	var outboxID uint
	err = db.QueryRowContext(ctx, `
SELECT id FROM job_alert_outbox WHERE job_id = $1
`, jobID).Scan(&outboxID)
	if err != nil {
		t.Fatal(err)
	}

	// Reopening must not enqueue another event.
	_, err = db.ExecContext(ctx, `
    UPDATE jobs SET status = 'paused' WHERE id = $1
`, jobID)
	if err != nil {
		t.Fatal(err)
	}

	_, err = db.ExecContext(ctx, `
    UPDATE jobs SET status = 'open' WHERE id = $1
`, jobID)
	if err != nil {
		t.Fatal(err)
	}

	err = db.QueryRowContext(ctx, `
SELECT COUNT(*) FROM job_alert_outbox WHERE job_id = $1
`, jobID).Scan(&count)
	if err != nil {
		t.Fatal(err)
	}
	if count != 1 {
		t.Fatalf("expected one publication event, got %d", count)
	}

	// Test the repository without claiming unrelated events.
	// A transaction rolls back any changes made by this section.
	tx, err := db.BeginTx(ctx, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer tx.Rollback()

	var attempts int
	var lockedUntil time.Time

	err = tx.QueryRowContext(ctx, `
UPDATE job_alert_outbox
SET status = 'processing',
    attempts = attempts + 1,
    locked_until = NOW() + INTERVAL '30 seconds'
WHERE id = $1
RETURNING attempts, locked_until
`, outboxID).Scan(&attempts, &lockedUntil)
	if err != nil {
		t.Fatal(err)
	}

	// The repository's completion method uses a separate connection.
	// Commit before exercising its lease checks.
	if err := tx.Commit(); err != nil {
		t.Fatal(err)
	}

	repo := NewSQLRepository(db)
	first := JobAlertOutboxItem{
		ID:          outboxID,
		JobID:       jobID,
		Attempts:    attempts,
		LockedUntil: lockedUntil,
	}

	if err := repo.MarkFailed(ctx, first, "temporary failure"); err != nil {
		t.Fatal(err)
	}

	var status string
	err = db.QueryRowContext(ctx, `
SELECT status FROM job_alert_outbox WHERE id = $1
`, outboxID).Scan(&status)
	if err != nil {
		t.Fatal(err)
	}
	if status != "pending" {
		t.Fatalf("expected pending retry, got %s", status)
	}

	// Force only our event to become retryable.
	_, err = db.ExecContext(ctx, `
UPDATE job_alert_outbox
SET next_attempt_at = NOW() - INTERVAL '1 second'
WHERE id = $1
`, outboxID)
	if err != nil {
		t.Fatal(err)
	}

	// ClaimNext is global, so verify no other eligible event exists.
	err = db.QueryRowContext(ctx, `
SELECT COUNT(*)
FROM job_alert_outbox
WHERE id <> $1
  AND (
(status = 'pending' AND next_attempt_at <= NOW())
OR
(status = 'processing' AND locked_until < NOW())
  )
`, outboxID).Scan(&count)
	if err != nil {
		t.Fatal(err)
	}
	if count != 0 {
		t.Skip("other claimable events exist; avoiding interference")
	}

	reclaimed, err := repo.ClaimNext(ctx, 30*time.Second)
	if err != nil {
		t.Fatal(err)
	}
	if reclaimed == nil || reclaimed.ID != outboxID {
		t.Fatal("expected isolated event to be reclaimed")
	}
	if reclaimed.Attempts != 2 {
		t.Fatalf("expected attempt 2, got %d", reclaimed.Attempts)
	}

	if err := repo.MarkCompleted(ctx, first); !errors.Is(
		err, ErrJobAlertOutboxLeaseLost,
	) {
		t.Fatalf("expected stale lease rejection, got %v", err)
	}

	if err := repo.MarkCompleted(ctx, *reclaimed); err != nil {
		t.Fatal(err)
	}

	err = db.QueryRowContext(ctx, `
SELECT status FROM job_alert_outbox WHERE id = $1
`, outboxID).Scan(&status)
	if err != nil {
		t.Fatal(err)
	}
	if status != "completed" {
		t.Fatalf("expected completed, got %s", status)
	}
}
func TestIntegration_JobAlertOutboxConcurrentClaims(t *testing.T) {
	dsn := os.Getenv("JOBIRA_TEST_DATABASE_URL")
	if dsn == "" {
		t.Skip("JOBIRA_TEST_DATABASE_URL not configured")
	}

	db, err := sql.Open("postgres", dsn)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = db.Close() })

	ctx := context.Background()

	var databaseName string
	if err := db.QueryRowContext(ctx,
		"SELECT current_database()",
	).Scan(&databaseName); err != nil {
		t.Fatal(err)
	}
	if databaseName != "jobira_test" {
		t.Fatalf("refusing database %q", databaseName)
	}

	email := fmt.Sprintf(
		"job-radar-concurrency-%d@example.test",
		time.Now().UnixNano(),
	)

	var userID uint
	err = db.QueryRowContext(ctx, `
INSERT INTO users (full_name, email, password_hash, role)
VALUES ('Job Radar Concurrency Test', $1, 'test-only', 'user')
RETURNING id
`, email).Scan(&userID)
	if err != nil {
		t.Fatal(err)
	}

	t.Cleanup(func() {
		_, cleanupErr := db.ExecContext(
			context.Background(),
			"DELETE FROM users WHERE id = $1",
			userID,
		)
		if cleanupErr != nil {
			t.Errorf("cleanup test user: %v", cleanupErr)
		}
	})

	var jobID uint
	err = db.QueryRowContext(ctx, `
INSERT INTO jobs (
client_id, title, description, location,
job_type, budget, status
)
VALUES (
$1, 'Job Radar Concurrency Test',
'Concurrent outbox claim fixture',
'London', 'domestic', 50, 'open'
)
RETURNING id
`, userID).Scan(&jobID)
	if err != nil {
		t.Fatal(err)
	}

	var outboxID uint
	err = db.QueryRowContext(ctx, `
SELECT id FROM job_alert_outbox WHERE job_id = $1
`, jobID).Scan(&outboxID)
	if err != nil {
		t.Fatal(err)
	}

	// Avoid claiming unrelated events in this shared test database.
	var otherClaimable int
	err = db.QueryRowContext(ctx, `
SELECT COUNT(*)
FROM job_alert_outbox
WHERE id <> $1
  AND (
(status = 'pending' AND next_attempt_at <= NOW())
OR
(status = 'processing' AND locked_until < NOW())
  )
`, outboxID).Scan(&otherClaimable)
	if err != nil {
		t.Fatal(err)
	}
	if otherClaimable != 0 {
		t.Skip("other claimable events exist; avoiding interference")
	}

	repo := NewSQLRepository(db)

	start := make(chan struct{})
	results := make(chan *JobAlertOutboxItem, 2)
	errs := make(chan error, 2)

	for i := 0; i < 2; i++ {
		go func() {
			<-start
			item, claimErr := repo.ClaimNext(ctx, 30*time.Second)
			results <- item
			errs <- claimErr
		}()
	}

	close(start)

	claimed := 0

	for i := 0; i < 2; i++ {
		item := <-results
		claimErr := <-errs

		if claimErr != nil {
			t.Fatal(claimErr)
		}

		if item != nil {
			if item.ID != outboxID {
				t.Fatalf("unexpected event claimed: %d", item.ID)
			}
			claimed++
		}
	}

	if claimed != 1 {
		t.Fatalf(
			"expected exactly one successful claim, got %d",
			claimed,
		)
	}

	var attempts int
	err = db.QueryRowContext(ctx, `
SELECT attempts
FROM job_alert_outbox
WHERE id = $1
`, outboxID).Scan(&attempts)
	if err != nil {
		t.Fatal(err)
	}

	if attempts != 1 {
		t.Fatalf("expected one processing attempt, got %d", attempts)
	}
}
