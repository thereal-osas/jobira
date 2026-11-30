package applications

import (
	"context"
	"database/sql"
	"errors"
	"testing"
)

func atomicRollbackAssertEmpty(
	t *testing.T,
	ctx context.Context,
	db *sql.DB,
	application *Application,
) {
	t.Helper()

	for _, table := range []string{
		"applications",
		"application_timeline",
		"user_usage",
		"user_daily_access",
	} {
		atomicLiveCount(
			t,
			ctx,
			db,
			"SELECT COUNT(*) FROM pg_temp."+table,
			0,
		)
	}

	if application.ID != 0 ||
		application.Status != "" ||
		!application.CreatedAt.IsZero() ||
		!application.UpdatedAt.IsZero() {
		t.Fatalf(
			"Failed transaction mutated application: %+v",
			application,
		)
	}
}

func atomicRollbackExec(
	t *testing.T,
	ctx context.Context,
	db *sql.DB,
	statement string,
) {
	t.Helper()

	if _, err := db.ExecContext(ctx, statement); err != nil {
		t.Fatal(err)
	}
}

func TestAtomicRollbackLive_AccessRejection(t *testing.T) {
	db, ctx := openAtomicApplicationLiveDB(t)
	repo := NewSQLRepository(db)

	application := atomicLiveApplication(10)

	denied := errors.New("fixture application allowance exhausted")

	checker := func(
		ctx context.Context,
		tx *sql.Tx,
		userID uint,
	) error {
		var count int

		err := tx.QueryRowContext(ctx, `
            SELECT COUNT(*)
            FROM pg_temp.user_usage
            WHERE user_id = $1
        `, userID).Scan(&count)

		if err != nil {
			return err
		}

		if count != 1 {
			return errors.New("usage initialization missing")
		}

		return denied
	}

	err := repo.CreateWithApplicationUsage(
		ctx,
		application,
		checker,
	)

	if !errors.Is(err, denied) {
		t.Fatalf("Expected access rejection, got %v", err)
	}

	atomicRollbackAssertEmpty(t, ctx, db, application)

	if err := repo.CreateWithApplicationUsage(
		ctx,
		application,
		atomicLiveAllow,
	); err != nil {
		t.Fatalf("Recovery failed: %v", err)
	}

	atomicLiveAssertCounters(t, ctx, db, 1)
}

func TestAtomicRollbackLive_ApplicationInsertFailure(t *testing.T) {
	db, ctx := openAtomicApplicationLiveDB(t)
	repo := NewSQLRepository(db)

	atomicRollbackExec(t, ctx, db, `
        ALTER TABLE pg_temp.applications
        ADD CONSTRAINT fixture_reject_application
        CHECK (proposed_rate < 1000)
    `)

	application := atomicLiveApplication(10)

	err := repo.CreateWithApplicationUsage(
		ctx,
		application,
		atomicLiveAllow,
	)

	if err == nil {
		t.Fatal("Expected application insertion failure")
	}

	atomicRollbackAssertEmpty(t, ctx, db, application)

	atomicRollbackExec(t, ctx, db, `
        ALTER TABLE pg_temp.applications
        DROP CONSTRAINT fixture_reject_application
    `)

	if err := repo.CreateWithApplicationUsage(
		ctx,
		application,
		atomicLiveAllow,
	); err != nil {
		t.Fatalf("Recovery failed: %v", err)
	}

	atomicLiveAssertCounters(t, ctx, db, 1)
}

func TestAtomicRollbackLive_CounterFailures(t *testing.T) {
	cases := []struct {
		name   string
		table  string
		column string
	}{
		{
			name:   "lifetime",
			table:  "user_usage",
			column: "application_count",
		},
		{
			name:   "daily",
			table:  "user_daily_access",
			column: "applications_today",
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			db, ctx := openAtomicApplicationLiveDB(t)
			repo := NewSQLRepository(db)

			atomicRollbackExec(t, ctx, db,
				"ALTER TABLE pg_temp."+tc.table+
					" ADD CONSTRAINT fixture_reject_counter"+
					" CHECK ("+tc.column+" = 0)",
			)

			application := atomicLiveApplication(10)

			err := repo.CreateWithApplicationUsage(
				ctx,
				application,
				atomicLiveAllow,
			)

			if err == nil {
				t.Fatal("Expected counter update failure")
			}

			atomicRollbackAssertEmpty(
				t, ctx, db, application,
			)

			atomicRollbackExec(t, ctx, db,
				"ALTER TABLE pg_temp."+tc.table+
					" DROP CONSTRAINT fixture_reject_counter",
			)

			if err := repo.CreateWithApplicationUsage(
				ctx,
				application,
				atomicLiveAllow,
			); err != nil {
				t.Fatalf("Recovery failed: %v", err)
			}

			atomicLiveAssertCounters(t, ctx, db, 1)
		})
	}
}

func TestAtomicRollbackLive_TimelineFailure(t *testing.T) {
	db, ctx := openAtomicApplicationLiveDB(t)
	repo := NewSQLRepository(db)

	first := atomicLiveApplication(10)

	if err := repo.CreateWithApplicationUsage(
		ctx,
		first,
		atomicLiveAllow,
	); err != nil {
		t.Fatal(err)
	}

	atomicLiveAssertCounters(t, ctx, db, 1)

	atomicRollbackExec(t, ctx, db, `
        ALTER TABLE pg_temp.application_timeline
        ADD CONSTRAINT fixture_reject_timeline
        CHECK (note <> 'Application submitted')
        NOT VALID
    `)

	second := atomicLiveApplication(11)

	err := repo.CreateWithApplicationUsage(
		ctx,
		second,
		atomicLiveAllow,
	)

	if err == nil {
		t.Fatal("Expected timeline insertion failure")
	}

	if second.ID != 0 ||
		second.Status != "" ||
		!second.CreatedAt.IsZero() ||
		!second.UpdatedAt.IsZero() {
		t.Fatal("Failed application was mutated")
	}

	atomicLiveAssertCounters(t, ctx, db, 1)

	atomicLiveCount(t, ctx, db, `
        SELECT COUNT(*)
        FROM pg_temp.applications
        WHERE job_id = 11
    `, 0)

	atomicRollbackExec(t, ctx, db, `
        ALTER TABLE pg_temp.application_timeline
        DROP CONSTRAINT fixture_reject_timeline
    `)

	if err := repo.CreateWithApplicationUsage(
		ctx,
		second,
		atomicLiveAllow,
	); err != nil {
		t.Fatalf("Recovery failed: %v", err)
	}

	atomicLiveAssertCounters(t, ctx, db, 2)
}
