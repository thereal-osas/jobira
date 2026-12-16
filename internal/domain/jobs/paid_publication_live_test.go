package jobs

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"net/url"
	"os"
	"sync"
	"testing"
	"time"

	"github.com/lib/pq"
)

func newLivePublicationRepository(
	t *testing.T,
) *SQLRepository {
	t.Helper()

	if os.Getenv("JOBIRA_LIVE_PUBLICATION_TEST") != "1" {
		t.Skip("live publication tests not enabled")
	}

	dsn := os.Getenv("JOBIRA_IDENTITY_TEST_DATABASE_URL")
	uri, err := url.Parse(dsn)

	if err != nil {
		t.Fatal(err)
	}

	if (uri.Hostname() != "localhost" &&
		uri.Hostname() != "127.0.0.1") ||
		uri.Port() != "5433" ||
		uri.Path != "/jobira_talent_test_20261212182541" {
		t.Fatal("tests require local Jobira database")
	}

	ctx, cancel := context.WithTimeout(
		context.Background(), 30*time.Second,
	)
	defer cancel()

	admin, err := sql.Open("postgres", dsn)
	if err != nil {
		t.Fatal(err)
	}

	t.Cleanup(func() {
		admin.Close()
	})

	if err := admin.PingContext(ctx); err != nil {
		t.Fatal(err)
	}

	var version int
	var dirty bool

	err = admin.QueryRowContext(ctx, `
        SELECT version, dirty
        FROM public.schema_migrations
    `).Scan(&version, &dirty)

	if err != nil || (version != 77 && version != 78) || dirty {
		t.Fatalf(
			"migration version=%d dirty=%v error=%v",
			version, dirty, err,
		)
	}

	schema := fmt.Sprintf(
		"publication_test_%d",
		time.Now().UnixNano(),
	)

	quoted := pq.QuoteIdentifier(schema)

	if _, err := admin.ExecContext(
		ctx, "CREATE SCHEMA "+quoted,
	); err != nil {
		t.Fatal(err)
	}

	t.Cleanup(func() {
		cleanup, cancel := context.WithTimeout(
			context.Background(), 30*time.Second,
		)
		defer cancel()

		if _, err := admin.ExecContext(
			cleanup,
			"DROP SCHEMA "+quoted+" CASCADE",
		); err != nil {
			t.Error(err)
		}
	})

	query := uri.Query()
	query.Set("search_path", schema)
	uri.RawQuery = query.Encode()

	db, err := sql.Open("postgres", uri.String())
	if err != nil {
		t.Fatal(err)
	}

	db.SetMaxOpenConns(16)
	db.SetMaxIdleConns(4)

	t.Cleanup(func() {
		db.Close()
	})

	var currentSchema string

	err = db.QueryRowContext(
		ctx, "SELECT current_schema()",
	).Scan(&currentSchema)

	if err != nil || currentSchema != schema {
		t.Fatalf(
			"unsafe schema=%s error=%v",
			currentSchema, err,
		)
	}

	tables := []string{
		"jobs",
		"job_posting_payments",
		"user_daily_access",
		"user_usage",
		"applications",
		"recruitment_hiring_outcomes",
	}

	for _, table := range tables {
		name := pq.QuoteIdentifier(table)

		statement := "CREATE TABLE " + name +
			" (LIKE public." + name +
			" INCLUDING ALL)"

		if _, err := db.ExecContext(
			ctx, statement,
		); err != nil {
			t.Fatal(err)
		}

		// LIKE INCLUDING ALL creates independent identity sequences.
		// Only ordinary sequence defaults require replacement.
		var identityColumn bool

		err := db.QueryRowContext(ctx, `
            SELECT is_identity = 'YES'
            FROM information_schema.columns
            WHERE table_schema = current_schema()
            AND table_name = $1
            AND column_name = 'id'
        `, table).Scan(&identityColumn)

		if err != nil {
			t.Fatal(err)
		}

		if identityColumn {
			continue
		}

		// Replace copied sequence defaults with
		// schema-local sequences to protect public data.
		sequence := pq.QuoteIdentifier(
			table + "_test_id_seq",
		)

		if _, err := db.ExecContext(
			ctx, "CREATE SEQUENCE "+sequence,
		); err != nil {
			t.Fatal(err)
		}

		statement = "ALTER TABLE " + name +
			" ALTER COLUMN id SET DEFAULT nextval('" +
			schema + "." + table +
			"_test_id_seq'::regclass)"

		if _, err := db.ExecContext(
			ctx, statement,
		); err != nil {
			t.Fatal(err)
		}
	}

	t.Logf("isolated test schema: %s", schema)

	return NewSQLRepository(db)
}

func publicationExec(
	t *testing.T,
	repo *SQLRepository,
	statement string,
	args ...interface{},
) {
	t.Helper()

	if _, err := repo.db.ExecContext(
		context.Background(),
		statement,
		args...,
	); err != nil {
		t.Fatal(err)
	}
}

func seedLivePublicationJob(
	t *testing.T,
	repo *SQLRepository,
	status string,
) {
	t.Helper()

	publicationExec(t, repo, `
        CREATE TABLE IF NOT EXISTS users
        (LIKE public.users INCLUDING ALL)
    `)

	publicationExec(t, repo, `
        INSERT INTO users (
            id, full_name, email, password_hash,
            role, account_family, account_status
        )
        VALUES (
            7, 'Publication Fixture',
            'publication@example.test', 'fixture',
            'client', 'household', 'active'
        )
        ON CONFLICT (id) DO NOTHING
    `)

	publicationExec(t, repo, `
        INSERT INTO jobs (
            id, client_id, title,
            description, location,
            job_type, listing_type, job_purpose,
            budget, status,
            created_at, updated_at
        )
        VALUES (
            42, 7, 'Cleaner required',
            'Domestic cleaning', 'London',
            'domestic', 'shift', 'personal_cleaning',
            1500, $1, NOW(), NOW()
        )
    `, status)
}

func seedLivePublicationPayment(
	t *testing.T,
	repo *SQLRepository,
	owner uint,
	category string,
	status string,
) {
	t.Helper()

	publicationExec(t, repo, `
        INSERT INTO job_posting_payments (
            id, job_id, user_id,
            job_type, amount_pence,
            currency, status,
            stripe_checkout_session_id,
            stripe_payment_intent_id,
            created_at, updated_at
        )
        VALUES (
            10, 42, $1,
            $2, 500, 'gbp', $3::varchar,
            'cs_publication_test',
            CASE WHEN $3::varchar = 'paid'
                THEN 'pi_publication_test'
                ELSE NULL
            END,
            NOW(), NOW()
        )
    `, owner, category, status)
}

func assertLivePublicationState(
	t *testing.T,
	repo *SQLRepository,
	expectedStatus string,
	expectedDaily int,
	expectedUsage int,
) {
	t.Helper()

	var status string
	var daily, usage int

	err := repo.db.QueryRow(`
        SELECT status
        FROM jobs
        WHERE id = 42
    `).Scan(&status)

	if err != nil {
		t.Fatal(err)
	}

	err = repo.db.QueryRow(`
        SELECT COALESCE(SUM(jobs_posted_today), 0)
        FROM user_daily_access
        WHERE user_id = 7
    `).Scan(&daily)

	if err != nil {
		t.Fatal(err)
	}

	err = repo.db.QueryRow(`
        SELECT COALESCE(SUM(job_post_count), 0)
        FROM user_usage
        WHERE user_id = 7
    `).Scan(&usage)

	if err != nil {
		t.Fatal(err)
	}

	if status != expectedStatus ||
		daily != expectedDaily ||
		usage != expectedUsage {
		t.Fatalf(
			"status=%s daily=%d usage=%d; expected %s/%d/%d",
			status, daily, usage,
			expectedStatus, expectedDaily, expectedUsage,
		)
	}
}

func TestLivePublicationEvidenceSecurity(t *testing.T) {
	tests := []struct {
		name          string
		owner         uint
		category      string
		paymentStatus string
	}{
		{"no_payment", 0, "", ""},
		{"pending_payment", 7, "domestic", "pending"},
		{"failed_payment", 7, "domestic", "failed"},
		{"wrong_owner", 8, "domestic", "paid"},
		{"wrong_category", 7, "commercial", "paid"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			repo := newLivePublicationRepository(t)

			seedLivePublicationJob(
				t, repo, StatusPendingPayment,
			)

			if tt.paymentStatus != "" {
				seedLivePublicationPayment(
					t, repo,
					tt.owner,
					tt.category,
					tt.paymentStatus,
				)
			}

			job, err := repo.PublishPaidJobAtomic(
				context.Background(),
				42, true, true,
			)

			if job != nil ||
				!errors.Is(err, ErrPaidPublicationRequired) {
				t.Fatalf("job=%+v error=%v", job, err)
			}

			assertLivePublicationState(
				t, repo, StatusPendingPayment, 0, 0,
			)
		})
	}
}

func TestLivePublicationConcurrentSecurity(t *testing.T) {
	repo := newLivePublicationRepository(t)

	seedLivePublicationJob(
		t, repo, StatusPendingPayment,
	)

	seedLivePublicationPayment(
		t, repo, 7, "domestic", "paid",
	)

	const workers = 12

	start := make(chan struct{})
	results := make(chan error, workers)

	var wg sync.WaitGroup

	for i := 0; i < workers; i++ {
		wg.Add(1)

		go func() {
			defer wg.Done()
			<-start

			ctx, cancel := context.WithTimeout(
				context.Background(),
				30*time.Second,
			)
			defer cancel()

			job, err := repo.PublishPaidJobAtomic(
				ctx, 42, true, true,
			)

			if err == nil &&
				(job == nil || job.Status != StatusOpen) {
				err = errors.New("invalid publication result")
			}

			results <- err
		}()
	}

	close(start)
	wg.Wait()
	close(results)

	for err := range results {
		if err != nil {
			t.Fatal(err)
		}
	}

	assertLivePublicationState(
		t, repo, StatusOpen, 1, 1,
	)

	t.Log("12 concurrent requests; exactly one counter increment")

	for i := 0; i < 5; i++ {
		if _, err := repo.PublishPaidJobAtomic(
			context.Background(), 42, true, true,
		); err != nil {
			t.Fatal(err)
		}
	}

	assertLivePublicationState(
		t, repo, StatusOpen, 1, 1,
	)

	t.Log("5 additional replays; counters unchanged")
}

func TestLivePublicationRollbackSecurity(t *testing.T) {
	for _, item := range []struct {
		table  string
		column string
	}{
		{"user_daily_access", "jobs_posted_today"},
		{"user_usage", "job_post_count"},
	} {
		t.Run(item.table, func(t *testing.T) {
			repo := newLivePublicationRepository(t)

			seedLivePublicationJob(
				t, repo, StatusPendingPayment,
			)

			seedLivePublicationPayment(
				t, repo, 7, "domestic", "paid",
			)

			table := pq.QuoteIdentifier(item.table)
			column := pq.QuoteIdentifier(item.column)

			publicationExec(t, repo,
				"ALTER TABLE "+table+
					" ADD CONSTRAINT test_reject_increment"+
					" CHECK ("+column+" = 0)",
			)

			job, err := repo.PublishPaidJobAtomic(
				context.Background(), 42, true, true,
			)

			var pgErr *pq.Error

			if job != nil ||
				!errors.As(err, &pgErr) ||
				pgErr.Code != "23514" {
				t.Fatalf(
					"job=%+v expected constraint failure; error=%v",
					job, err,
				)
			}

			assertLivePublicationState(
				t, repo, StatusPendingPayment, 0, 0,
			)

			var paymentStatus string

			err = repo.db.QueryRow(`
                SELECT status
                FROM job_posting_payments
                WHERE id = 10
            `).Scan(&paymentStatus)

			if err != nil || paymentStatus != "paid" {
				t.Fatalf(
					"payment=%s error=%v",
					paymentStatus, err,
				)
			}

			publicationExec(t, repo,
				"ALTER TABLE "+table+
					" DROP CONSTRAINT test_reject_increment",
			)

			if _, err := repo.PublishPaidJobAtomic(
				context.Background(), 42, true, true,
			); err != nil {
				t.Fatal(err)
			}

			assertLivePublicationState(
				t, repo, StatusOpen, 1, 1,
			)
		})
	}
}

func TestLivePublicationUpdateSecurity(t *testing.T) {
	t.Run("unpaid_status_bypass", func(t *testing.T) {
		repo := newLivePublicationRepository(t)

		seedLivePublicationJob(
			t, repo, StatusPendingPayment,
		)

		job, err := repo.GetByID(
			context.Background(), 42,
		)
		if err != nil {
			t.Fatal(err)
		}

		job.Status = StatusOpen

		err = repo.UpdateProtected(
			legacyMutationContext(),
			job,
			StatusPendingPayment,
			job.UpdatedAt,
		)

		if !errors.Is(err, ErrInvalidStatusTransition) {
			t.Fatalf("unexpected error: %v", err)
		}

		assertLivePublicationState(
			t, repo, StatusPendingPayment, 0, 0,
		)
	})

	t.Run("unauthorized_household_category_change", func(t *testing.T) {
		repo := newLivePublicationRepository(t)

		seedLivePublicationJob(
			t, repo, StatusPendingPayment,
		)

		seedLivePublicationPayment(
			t, repo, 7, "domestic", "pending",
		)

		job, err := repo.GetByID(
			context.Background(), 42,
		)
		if err != nil {
			t.Fatal(err)
		}

		job.JobType = "commercial"

		err = repo.UpdateProtected(
			legacyMutationContext(),
			job,
			StatusPendingPayment,
			job.UpdatedAt,
		)

		if !errors.Is(err, ErrForbidden) {
			t.Fatalf("unexpected error: %v", err)
		}

		stored, err := repo.GetByID(
			context.Background(), 42,
		)

		if err != nil || stored.JobType != "domestic" {
			t.Fatalf("job=%+v error=%v", stored, err)
		}
	})

	t.Run("stale_edit_after_publication", func(t *testing.T) {
		repo := newLivePublicationRepository(t)

		seedLivePublicationJob(
			t, repo, StatusPendingPayment,
		)

		seedLivePublicationPayment(
			t, repo, 7, "domestic", "paid",
		)

		stale, err := repo.GetByID(
			context.Background(), 42,
		)
		if err != nil {
			t.Fatal(err)
		}

		if _, err := repo.PublishPaidJobAtomic(
			context.Background(), 42, true, true,
		); err != nil {
			t.Fatal(err)
		}

		stale.Title = "Stale edit"

		err = repo.UpdateProtected(
			legacyMutationContext(),
			stale,
			StatusPendingPayment,
			stale.UpdatedAt,
		)

		if !errors.Is(err, ErrConcurrentJobUpdate) {
			t.Fatalf("unexpected error: %v", err)
		}

		assertLivePublicationState(
			t, repo, StatusOpen, 1, 1,
		)
	})

	t.Run("stale_edit_after_legitimate_update", func(t *testing.T) {
		repo := newLivePublicationRepository(t)

		seedLivePublicationJob(t, repo, StatusOpen)

		job, err := repo.GetByID(
			context.Background(), 42,
		)
		if err != nil {
			t.Fatal(err)
		}

		stale := *job

		job.Title = "Updated title"

		if err := repo.UpdateProtected(
			legacyMutationContext(),
			job, StatusOpen, job.UpdatedAt,
		); err != nil {
			t.Fatal(err)
		}

		stale.Title = "Stale title"

		err = repo.UpdateProtected(
			legacyMutationContext(),
			&stale, StatusOpen, stale.UpdatedAt,
		)

		if !errors.Is(err, ErrConcurrentJobUpdate) {
			t.Fatalf("unexpected error: %v", err)
		}

		stored, err := repo.GetByID(
			context.Background(), 42,
		)

		if err != nil || stored.Title != "Updated title" {
			t.Fatalf("job=%+v error=%v", stored, err)
		}
	})
}
