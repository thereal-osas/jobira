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

func newLiveAtomicCompletionRepository(
	t *testing.T,
) (*SQLRepository, context.Context) {
	t.Helper()

	dsn := os.Getenv("JOBIRA_TEST_DATABASE_URL")
	if dsn == "" {
		t.Fatal("JOBIRA_TEST_DATABASE_URL is required")
	}

	ctx, cancel := context.WithTimeout(
		context.Background(), 30*time.Second,
	)
	t.Cleanup(cancel)

	adminDB, err := sql.Open("postgres", dsn)
	if err != nil {
		t.Fatal(err)
	}

	t.Cleanup(func() {
		_ = adminDB.Close()
	})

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
		"atomic_completion_%d",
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

		if _, err := adminDB.ExecContext(
			cleanupCtx,
			"DROP SCHEMA "+pq.QuoteIdentifier(schema)+" CASCADE",
		); err != nil {
			t.Errorf("schema cleanup failed: %v", err)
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

	t.Cleanup(func() {
		_ = db.Close()
	})

	db.SetMaxOpenConns(8)

	var actualSchema string

	if err := db.QueryRowContext(
		ctx, "SELECT current_schema()",
	).Scan(&actualSchema); err != nil {
		t.Fatal(err)
	}

	if actualSchema != schema {
		t.Fatal("test schema isolation failed")
	}

	_, err = db.ExecContext(ctx, `
        CREATE TABLE jobs (
            id BIGINT PRIMARY KEY,
            status TEXT NOT NULL,
            updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
        );

        CREATE TABLE bookings (
            id BIGINT PRIMARY KEY,
            job_id BIGINT NOT NULL REFERENCES jobs(id),
            cleaner_id BIGINT NOT NULL,
            status TEXT NOT NULL,
            completed_at TIMESTAMPTZ,
            cancelled_at TIMESTAMPTZ,
            cancellation_reason TEXT,
            cancelled_by BIGINT,
            updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
        );
    `)

	if err != nil {
		t.Fatal(err)
	}

	return NewSQLRepository(db), ctx
}

func seedLiveAtomicCompletion(
	t *testing.T,
	repo *SQLRepository,
	ctx context.Context,
	jobStatus string,
	bookingStatus string,
) {
	t.Helper()

	if _, err := repo.db.ExecContext(ctx, `
        INSERT INTO jobs (id, status)
        VALUES (7, $1)
    `, jobStatus); err != nil {
		t.Fatal(err)
	}

	if _, err := repo.db.ExecContext(ctx, `
        INSERT INTO bookings (
            id, job_id, cleaner_id, status
        )
        VALUES (1, 7, 8, $1)
    `, bookingStatus); err != nil {
		t.Fatal(err)
	}
}

func assertLiveAtomicCompletion(
	t *testing.T,
	repo *SQLRepository,
	ctx context.Context,
	expectedJob string,
	expectedBooking string,
) {
	t.Helper()

	var jobStatus, bookingStatus string
	var completedAt, cancelledAt sql.NullTime

	err := repo.db.QueryRowContext(ctx, `
        SELECT j.status,
               b.status,
               b.completed_at,
               b.cancelled_at
        FROM jobs j
        JOIN bookings b ON b.job_id = j.id
        WHERE b.id = 1
    `).Scan(
		&jobStatus,
		&bookingStatus,
		&completedAt,
		&cancelledAt,
	)

	if err != nil {
		t.Fatal(err)
	}

	if jobStatus != expectedJob ||
		bookingStatus != expectedBooking {
		t.Fatalf(
			"expected job=%s booking=%s, got job=%s booking=%s",
			expectedJob, expectedBooking,
			jobStatus, bookingStatus,
		)
	}

	if completedAt.Valid != (expectedBooking == "completed") {
		t.Fatal("incorrect completion timestamp")
	}

	if cancelledAt.Valid != (expectedBooking == "cancelled") {
		t.Fatal("incorrect cancellation timestamp")
	}
}

func TestLiveAtomicCompletionLegitimate(t *testing.T) {
	cases := []struct {
		name    string
		job     string
		booking string
	}{
		{"open_confirmed", "open", "confirmed"},
		{"open_in_progress", "open", "in_progress"},
		{"paused", "paused", "confirmed"},
		{"closed", "closed", "confirmed"},
		{"already_completed_job", "completed", "confirmed"},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			repo, ctx := newLiveAtomicCompletionRepository(t)

			seedLiveAtomicCompletion(
				t, repo, ctx, tc.job, tc.booking,
			)

			err := repo.CompleteWithJobTransaction(
				ctx, 1, 7, 8,
			)

			if err != nil {
				t.Fatal(err)
			}

			assertLiveAtomicCompletion(
				t, repo, ctx, "completed", "completed",
			)
		})
	}
}

func TestLiveAtomicCompletionProtection(t *testing.T) {
	cases := []struct {
		name      string
		job       string
		booking   string
		bookingID uint
		jobID     uint
		cleanerID uint
	}{
		{"unpaid", "pending_payment", "confirmed", 1, 7, 8},
		{"draft", "draft", "confirmed", 1, 7, 8},
		{"wrong_cleaner", "open", "confirmed", 1, 7, 9},
		{"wrong_job", "open", "confirmed", 1, 99, 8},
		{"missing_booking", "open", "confirmed", 99, 7, 8},
		{"unconfirmed_booking", "open", "pending", 1, 7, 8},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			repo, ctx := newLiveAtomicCompletionRepository(t)

			seedLiveAtomicCompletion(
				t, repo, ctx, tc.job, tc.booking,
			)

			err := repo.CompleteWithJobTransaction(
				ctx,
				tc.bookingID,
				tc.jobID,
				tc.cleanerID,
			)

			if !errors.Is(err, ErrBookingConflict) {
				t.Fatalf("expected conflict, got %v", err)
			}

			assertLiveAtomicCompletion(
				t, repo, ctx, tc.job, tc.booking,
			)
		})
	}
}

func TestLiveAtomicCompletionRollback(t *testing.T) {
	for _, target := range []string{"jobs", "bookings"} {
		t.Run(target, func(t *testing.T) {
			repo, ctx := newLiveAtomicCompletionRepository(t)

			seedLiveAtomicCompletion(
				t, repo, ctx, "open", "confirmed",
			)

			_, err := repo.db.ExecContext(ctx,
				"ALTER TABLE "+pq.QuoteIdentifier(target)+
					" ADD CONSTRAINT reject_completion "+
					" CHECK (status <> 'completed')",
			)

			if err != nil {
				t.Fatal(err)
			}

			err = repo.CompleteWithJobTransaction(
				ctx, 1, 7, 8,
			)

			var pgErr *pq.Error

			if !errors.As(err, &pgErr) ||
				pgErr.Code != "23514" {
				t.Fatalf(
					"expected database constraint failure, got %v",
					err,
				)
			}

			assertLiveAtomicCompletion(
				t, repo, ctx, "open", "confirmed",
			)

			_, err = repo.db.ExecContext(ctx,
				"ALTER TABLE "+pq.QuoteIdentifier(target)+
					" DROP CONSTRAINT reject_completion",
			)

			if err != nil {
				t.Fatal(err)
			}

			if err := repo.CompleteWithJobTransaction(
				ctx, 1, 7, 8,
			); err != nil {
				t.Fatalf("retry failed: %v", err)
			}

			assertLiveAtomicCompletion(
				t, repo, ctx, "completed", "completed",
			)
		})
	}
}

func TestLiveAtomicCompletionConcurrency(t *testing.T) {
	for _, mode := range []string{
		"duplicate_completion",
		"completion_vs_cancellation",
	} {
		t.Run(mode, func(t *testing.T) {
			repo, ctx := newLiveAtomicCompletionRepository(t)

			seedLiveAtomicCompletion(
				t, repo, ctx, "open", "in_progress",
			)

			start := make(chan struct{})
			results := make(chan error, 2)

			var wg sync.WaitGroup
			wg.Add(2)

			go func() {
				defer wg.Done()
				<-start

				results <- repo.CompleteWithJobTransaction(
					ctx, 1, 7, 8,
				)
			}()

			go func() {
				defer wg.Done()
				<-start

				if mode == "duplicate_completion" {
					results <- repo.CompleteWithJobTransaction(
						ctx, 1, 7, 8,
					)
				} else {
					results <- repo.Cancel(
						ctx, 1, 5, "client unavailable",
					)
				}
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
					t.Fatalf("unexpected error: %v", err)
				}
			}

			if successes != 1 || conflicts != 1 {
				t.Fatalf(
					"expected one success and one conflict, got %d/%d",
					successes, conflicts,
				)
			}

			var status string

			if err := repo.db.QueryRowContext(ctx, `
                SELECT status FROM bookings WHERE id = 1
            `).Scan(&status); err != nil {
				t.Fatal(err)
			}

			switch status {
			case "completed":
				assertLiveAtomicCompletion(
					t, repo, ctx, "completed", "completed",
				)

			case "cancelled":
				if mode == "duplicate_completion" {
					t.Fatal("duplicate completion cancelled booking")
				}

				assertLiveAtomicCompletion(
					t, repo, ctx, "open", "cancelled",
				)

			default:
				t.Fatalf("unexpected final status %s", status)
			}
		})
	}
}
