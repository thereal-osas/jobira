package payg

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

func newLivePAYGAtomicRepository(t *testing.T) *SQLRepository {
	t.Helper()

	if os.Getenv("JOBIRA_LIVE_PAYG_TEST") != "1" {
		t.Skip("live PAYG testing not enabled")
	}

	databaseURL := os.Getenv("JOBIRA_IDENTITY_TEST_DATABASE_URL")

	parsed, err := url.Parse(databaseURL)
	if err != nil {
		t.Fatal(err)
	}

	if (parsed.Hostname() != "localhost" &&
		parsed.Hostname() != "127.0.0.1") ||
		parsed.Port() != "5433" ||
		parsed.Path != "/jobira_identity_test" {
		t.Fatal("live tests require local Jobira database")
	}

	adminDB, err := sql.Open("postgres", databaseURL)
	if err != nil {
		t.Fatal(err)
	}

	t.Cleanup(func() {
		adminDB.Close()
	})

	ctx, cancel := context.WithTimeout(
		context.Background(),
		15*time.Second,
	)
	defer cancel()

	if err := adminDB.PingContext(ctx); err != nil {
		t.Fatal(err)
	}

	var version int
	var dirty bool

	err = adminDB.QueryRowContext(ctx,
		`SELECT version, dirty FROM public.schema_migrations`,
	).Scan(&version, &dirty)

	if err != nil {
		t.Fatal(err)
	}

	if (version != 53 && version != 61) || dirty {
		t.Fatal("migration 53 or 61 must be applied cleanly")
	}

	schema := fmt.Sprintf(
		"payg_atomic_test_%d",
		time.Now().UnixNano(),
	)

	if _, err := adminDB.ExecContext(
		ctx,
		"CREATE SCHEMA "+pq.QuoteIdentifier(schema),
	); err != nil {
		t.Fatal(err)
	}

	t.Cleanup(func() {
		cleanupCtx, cancel := context.WithTimeout(
			context.Background(),
			15*time.Second,
		)
		defer cancel()

		if _, err := adminDB.ExecContext(
			cleanupCtx,
			"DROP SCHEMA "+pq.QuoteIdentifier(schema)+" CASCADE",
		); err != nil {
			t.Errorf("schema cleanup failed: %v", err)
		}
	})

	params := parsed.Query()
	params.Set("search_path", schema)
	parsed.RawQuery = params.Encode()

	db, err := sql.Open("postgres", parsed.String())
	if err != nil {
		t.Fatal(err)
	}

	t.Cleanup(func() {
		db.Close()
	})

	db.SetMaxOpenConns(12)
	db.SetMaxIdleConns(4)

	var currentSchema string

	if err := db.QueryRowContext(
		ctx,
		`SELECT current_schema()`,
	).Scan(&currentSchema); err != nil {
		t.Fatal(err)
	}

	if currentSchema != schema {
		t.Fatal("isolated schema verification failed")
	}

	if _, err := db.ExecContext(ctx, `
        CREATE TABLE job_posting_payments
        (LIKE public.job_posting_payments INCLUDING ALL)
    `); err != nil {
		t.Fatal(err)
	}

	// Remove the copied public sequence default.
	// All test payment IDs are supplied explicitly.
	if _, err := db.ExecContext(ctx, `
        ALTER TABLE job_posting_payments
        ALTER COLUMN id DROP DEFAULT
    `); err != nil {
		t.Fatal(err)
	}

	restoreLivePAYGIndexNames(t, db, schema)

	return NewSQLRepository(db)
}

func seedLiveAtomicPayment(
	t *testing.T,
	repo *SQLRepository,
	id uint,
	jobID uint,
	sessionID string,
	intentID string,
	status string,
) {
	t.Helper()

	_, err := repo.db.Exec(`
        INSERT INTO job_posting_payments (
            id,
            job_id,
            user_id,
            job_type,
            amount_pence,
            currency,
            stripe_checkout_session_id,
            stripe_payment_intent_id,
            status
        )
        VALUES (
            $1, $2, 30, 'domestic', 500, 'gbp',
            NULLIF($3, ''), NULLIF($4, ''), $5
        )
    `, id, jobID, sessionID, intentID, status)

	if err != nil {
		t.Fatal(err)
	}
}

func assertLiveAtomicPayment(
	t *testing.T,
	repo *SQLRepository,
	id uint,
	status string,
	intent string,
) {
	t.Helper()

	payment, err := repo.GetByID(
		context.Background(),
		id,
	)

	if err != nil {
		t.Fatal(err)
	}

	if payment == nil ||
		payment.Status != status ||
		payment.StripePaymentIntentID != intent {
		t.Fatalf(
			"unexpected payment state: %+v; expected %s/%s",
			payment, status, intent,
		)
	}
}

func TestLivePAYGConcurrentCompletion(t *testing.T) {
	repo := newLivePAYGAtomicRepository(t)

	seedLiveAtomicPayment(
		t, repo, 10, 20,
		"cs_concurrent", "", PaymentStatusPending,
	)

	const workers = 12

	ctx, cancel := context.WithTimeout(
		context.Background(),
		20*time.Second,
	)
	defer cancel()

	start := make(chan struct{})
	results := make(chan error, workers)

	var wg sync.WaitGroup

	for i := 0; i < workers; i++ {
		wg.Add(1)

		go func() {
			defer wg.Done()
			<-start

			payment, err := repo.CompletePaymentAtomic(
				ctx, 10,
				"cs_concurrent",
				"pi_concurrent",
			)

			if err == nil &&
				(payment == nil ||
					payment.Status != PaymentStatusPaid ||
					payment.StripePaymentIntentID != "pi_concurrent") {
				err = errors.New("incorrect concurrent result")
			}

			results <- err
		}()
	}

	close(start)
	wg.Wait()
	close(results)

	count := 0

	for err := range results {
		if err != nil {
			t.Error(err)
		} else {
			count++
		}
	}

	if count != workers {
		t.Fatalf("expected %d successful completions, got %d", workers, count)
	}

	assertLiveAtomicPayment(
		t, repo, 10,
		PaymentStatusPaid, "pi_concurrent",
	)

	var paidCount int

	if err := repo.db.QueryRow(`
        SELECT COUNT(*)
        FROM job_posting_payments
        WHERE job_id = 20 AND status = 'paid'
    `).Scan(&paidCount); err != nil {
		t.Fatal(err)
	}

	if paidCount != 1 {
		t.Fatalf("expected one paid row, got %d", paidCount)
	}
}

func TestLivePAYGConcurrentIntentConflict(t *testing.T) {
	t.Run("same payment different intents", func(t *testing.T) {
		repo := newLivePAYGAtomicRepository(t)

		seedLiveAtomicPayment(
			t, repo, 10, 20,
			"cs_conflict", "", PaymentStatusPending,
		)

		type result struct {
			intent string
			err    error
		}

		results := make(chan result, 2)
		start := make(chan struct{})

		ctx, cancel := context.WithTimeout(
			context.Background(),
			20*time.Second,
		)
		defer cancel()

		for _, intent := range []string{"pi_first", "pi_second"} {
			go func(intent string) {
				<-start

				_, err := repo.CompletePaymentAtomic(
					ctx, 10, "cs_conflict", intent,
				)

				results <- result{intent, err}
			}(intent)
		}

		close(start)

		successes := 0
		conflicts := 0
		winningIntent := ""

		for i := 0; i < 2; i++ {
			r := <-results

			if r.err == nil {
				successes++
				winningIntent = r.intent
			} else if errors.Is(r.err, ErrInvalidPaymentIntent) {
				conflicts++
			} else {
				t.Fatal(r.err)
			}
		}

		if successes != 1 || conflicts != 1 {
			t.Fatalf("expected one success and one conflict")
		}

		assertLiveAtomicPayment(
			t, repo, 10,
			PaymentStatusPaid, winningIntent,
		)
	})

	t.Run("different payments same intent", func(t *testing.T) {
		repo := newLivePAYGAtomicRepository(t)

		seedLiveAtomicPayment(
			t, repo, 10, 20,
			"cs_first", "", PaymentStatusPending,
		)

		seedLiveAtomicPayment(
			t, repo, 11, 21,
			"cs_second", "", PaymentStatusPending,
		)

		type result struct {
			id  uint
			err error
		}

		results := make(chan result, 2)
		start := make(chan struct{})

		ctx, cancel := context.WithTimeout(
			context.Background(),
			20*time.Second,
		)
		defer cancel()

		for _, item := range []struct {
			id      uint
			session string
		}{
			{10, "cs_first"},
			{11, "cs_second"},
		} {
			go func(id uint, session string) {
				<-start

				_, err := repo.CompletePaymentAtomic(
					ctx, id, session, "pi_shared",
				)

				results <- result{id, err}
			}(item.id, item.session)
		}

		close(start)

		successes := 0
		conflicts := 0

		for i := 0; i < 2; i++ {
			r := <-results

			if r.err == nil {
				successes++

				assertLiveAtomicPayment(
					t, repo, r.id,
					PaymentStatusPaid, "pi_shared",
				)
			} else if errors.Is(r.err, ErrInvalidPaymentIntent) {
				conflicts++

				assertLiveAtomicPayment(
					t, repo, r.id,
					PaymentStatusPending, "",
				)
			} else {
				t.Fatal(r.err)
			}
		}

		if successes != 1 || conflicts != 1 {
			t.Fatal("cross-payment intent reuse was not prevented")
		}
	})
}

func TestLivePAYGDatabaseConstraints(t *testing.T) {
	cases := []struct {
		name         string
		jobID        uint
		session      string
		intent       string
		status       string
		expectedCode string
	}{
		{
			"duplicate pending payment",
			20, "cs_other", "",
			PaymentStatusPending, "23505",
		},
		{
			"duplicate paid payment",
			20, "cs_other", "pi_other",
			PaymentStatusPaid, "23505",
		},
		{
			"paid without intent",
			21, "cs_other", "",
			PaymentStatusPaid, "23514",
		},
		{
			"paid without checkout",
			21, "", "pi_other",
			PaymentStatusPaid, "23514",
		},
		{
			"duplicate checkout",
			21, "cs_original", "",
			PaymentStatusPending, "23505",
		},
		{
			"historical failed payment",
			20, "cs_failed", "",
			PaymentStatusFailed, "",
		},
		{
			"historical cancelled payment",
			20, "cs_cancelled", "",
			PaymentStatusCancelled, "",
		},
		{
			"historical expired payment",
			20, "cs_expired", "",
			PaymentStatusExpired, "",
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			repo := newLivePAYGAtomicRepository(t)

			seedLiveAtomicPayment(
				t, repo, 10, 20,
				"cs_original", "", PaymentStatusPending,
			)

			_, err := repo.db.Exec(`
                INSERT INTO job_posting_payments (
                    id, job_id, user_id,
                    job_type, amount_pence, currency,
                    stripe_checkout_session_id,
                    stripe_payment_intent_id,
                    status
                )
                VALUES (
                    11, $1, 30, 'domestic', 500, 'gbp',
                    NULLIF($2, ''), NULLIF($3, ''), $4
                )
            `, tc.jobID, tc.session, tc.intent, tc.status)

			if tc.expectedCode == "" {
				if err != nil {
					t.Fatal(err)
				}
				return
			}

			var pqErr *pq.Error

			if !errors.As(err, &pqErr) ||
				string(pqErr.Code) != tc.expectedCode {
				t.Fatalf(
					"expected PostgreSQL error %s, got %v",
					tc.expectedCode, err,
				)
			}

			assertLiveAtomicPayment(
				t, repo, 10,
				PaymentStatusPending, "",
			)
		})
	}
}

func TestLivePAYGAtomicFailureProtection(t *testing.T) {
	t.Run("database failure rolls back both fields", func(t *testing.T) {
		repo := newLivePAYGAtomicRepository(t)

		seedLiveAtomicPayment(
			t, repo, 10, 20,
			"cs_failure", "", PaymentStatusPending,
		)

		_, err := repo.db.Exec(`
            ALTER TABLE job_posting_payments
            ADD CONSTRAINT simulated_payment_failure
            CHECK (status <> 'paid')
        `)

		if err != nil {
			t.Fatal(err)
		}

		payment, err := repo.CompletePaymentAtomic(
			context.Background(),
			10, "cs_failure", "pi_failure",
		)

		var pqErr *pq.Error

		if payment != nil ||
			!errors.As(err, &pqErr) ||
			string(pqErr.Code) != "23514" ||
			pqErr.Constraint != "simulated_payment_failure" {
			t.Fatalf("expected database failure, got %v, %v", payment, err)
		}

		assertLiveAtomicPayment(
			t, repo, 10,
			PaymentStatusPending, "",
		)

		if _, err := repo.db.Exec(`
            ALTER TABLE job_posting_payments
            DROP CONSTRAINT simulated_payment_failure
        `); err != nil {
			t.Fatal(err)
		}

		if _, err := repo.CompletePaymentAtomic(
			context.Background(),
			10, "cs_failure", "pi_failure",
		); err != nil {
			t.Fatal(err)
		}

		assertLiveAtomicPayment(
			t, repo, 10,
			PaymentStatusPaid, "pi_failure",
		)
	})

	t.Run("cancelled context leaves payment unchanged", func(t *testing.T) {
		repo := newLivePAYGAtomicRepository(t)

		seedLiveAtomicPayment(
			t, repo, 10, 20,
			"cs_cancel", "", PaymentStatusPending,
		)

		ctx, cancel := context.WithCancel(context.Background())
		cancel()

		payment, err := repo.CompletePaymentAtomic(
			ctx, 10, "cs_cancel", "pi_cancel",
		)

		if payment != nil || !errors.Is(err, context.Canceled) {
			t.Fatalf("expected cancelled context, got %v, %v", payment, err)
		}

		assertLiveAtomicPayment(
			t, repo, 10,
			PaymentStatusPending, "",
		)
	})

	t.Run("wrong checkout cannot complete payment", func(t *testing.T) {
		repo := newLivePAYGAtomicRepository(t)

		seedLiveAtomicPayment(
			t, repo, 10, 20,
			"cs_correct", "", PaymentStatusPending,
		)

		payment, err := repo.CompletePaymentAtomic(
			context.Background(),
			10, "cs_wrong", "pi_wrong",
		)

		if payment != nil || !errors.Is(err, ErrInvalidPayment) {
			t.Fatalf("expected invalid payment, got %v, %v", payment, err)
		}

		assertLiveAtomicPayment(
			t, repo, 10,
			PaymentStatusPending, "",
		)
	})
}

func restoreLivePAYGIndexNames(
	t *testing.T,
	db *sql.DB,
	schema string,
) {
	t.Helper()

	ctx, cancel := context.WithTimeout(
		context.Background(),
		15*time.Second,
	)
	defer cancel()

	expectedIndexes := []string{
		"uq_payg_payment_intent",
		"uq_payg_active_payment_per_job",
		"idx_job_posting_payments_checkout_session",
	}

	for _, expected := range expectedIndexes {
		var copiedName string

		err := db.QueryRowContext(ctx, `
            SELECT copied_index.relname
            FROM pg_index original
            JOIN pg_class original_index
                ON original_index.oid = original.indexrelid
            JOIN pg_index copied
                ON copied.indrelid =
                    'job_posting_payments'::regclass
            JOIN pg_class copied_index
                ON copied_index.oid = copied.indexrelid
            WHERE original.indrelid =
                'public.job_posting_payments'::regclass
              AND original_index.relname = $1
              AND copied.indisunique = original.indisunique
              AND pg_get_indexdef(copied.indexrelid, 1, true) =
                  pg_get_indexdef(original.indexrelid, 1, true)
              AND pg_get_expr(copied.indpred, copied.indrelid)
                  IS NOT DISTINCT FROM
                  pg_get_expr(original.indpred, original.indrelid)
        `, expected).Scan(&copiedName)

		if err != nil {
			t.Fatalf(
				"cannot locate copied index %s: %v",
				expected, err,
			)
		}

		if copiedName == expected {
			continue
		}

		query := "ALTER INDEX " +
			pq.QuoteIdentifier(schema) + "." +
			pq.QuoteIdentifier(copiedName) +
			" RENAME TO " +
			pq.QuoteIdentifier(expected)

		if _, err := db.ExecContext(ctx, query); err != nil {
			t.Fatalf(
				"cannot restore index %s: %v",
				expected, err,
			)
		}

		t.Logf(
			"isolated index restored: %s -> %s",
			copiedName, expected,
		)
	}
}
