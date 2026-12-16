package bookings

import (
	"context"
	"database/sql"
	"errors"
	"net/url"
	"os"
	"testing"
	"time"

	"github.com/lib/pq"
	"github.com/rodrigueghenda/jobira/internal/bookingsecurity"
)

func TestClosureContentionLive(t *testing.T) {
	dsn := os.Getenv("JOBIRA_TALENT_TEST_DATABASE_URL")
	if dsn == "" {
		t.Skip("Isolated database not configured")
	}

	u, err := url.Parse(dsn)
	if err != nil || u.Hostname() != "localhost" ||
		u.Port() != "5433" ||
		u.Path != "/jobira_talent_test_20261212182541" {
		t.Fatal("Unsafe database target")
	}

	db, err := sql.Open("postgres", dsn)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	db.SetMaxOpenConns(2)

	ctx, cancel := context.WithTimeout(
		context.Background(), 20*time.Second,
	)
	defer cancel()

	var database string
	if err := db.QueryRowContext(
		ctx, "SELECT current_database()",
	).Scan(&database); err != nil {
		t.Fatal(err)
	}

	if database != "jobira_talent_test_20261212182541" {
		t.Fatal("Unexpected database identity")
	}

	var userID uint

	email := "closure-contention-" +
		time.Now().UTC().Format("20060102150405.000000000") +
		"@example.invalid"

	err = db.QueryRowContext(ctx, `
        INSERT INTO users (
            full_name,
            email,
            password_hash,
            role,
            account_family,
            account_status
        )
        VALUES (
            'Closure Contention Fixture',
            $1,
            'test-only',
            'client',
            'household',
            'active'
        )
        RETURNING id
    `, email).Scan(&userID)

	if err != nil {
		t.Fatal(err)
	}

	defer func() {
		cleanupCtx, cancel := context.WithTimeout(
			context.Background(), 5*time.Second,
		)
		defer cancel()

		result, err := db.ExecContext(cleanupCtx, `
            DELETE FROM users
            WHERE id = $1 AND email = $2
        `, userID, email)

		if err != nil {
			t.Errorf("fixture cleanup failed: %v", err)
			return
		}

		affected, err := result.RowsAffected()
		if err != nil || affected != 1 {
			t.Errorf("unexpected fixture cleanup count: %d, %v", affected, err)
			return
		}

		var remaining int
		err = db.QueryRowContext(cleanupCtx, `
            SELECT COUNT(*) FROM users WHERE email = $1
        `, email).Scan(&remaining)

		if err != nil || remaining != 0 {
			t.Errorf("fixture remains: %d, %v", remaining, err)
			return
		}

		t.Log("Synthetic account cleanup: GREEN")
	}()

	begin := func(t *testing.T) *sql.Tx {
		t.Helper()

		tx, err := db.BeginTx(ctx, nil)
		if err != nil {
			t.Fatal(err)
		}

		t.Cleanup(func() { _ = tx.Rollback() })

		if _, err := tx.ExecContext(ctx,
			"SET LOCAL lock_timeout = '250ms'",
		); err != nil {
			t.Fatal(err)
		}

		return tx
	}

	expectBlocked := func(t *testing.T, err error) {
		t.Helper()

		var pgErr *pq.Error
		if !errors.As(err, &pgErr) ||
			string(pgErr.Code) != "55P03" {
			t.Fatalf("expected lock contention, got %v", err)
		}
	}

	lock := func(tx *sql.Tx) error {
		return bookingsecurity.LockBookingUsers(
			ctx, tx, userID, userID,
		)
	}

	update := func(tx *sql.Tx) error {
		_, err := tx.ExecContext(ctx, `
            UPDATE users
            SET account_status = account_status
            WHERE id = $1
        `, userID)

		return err
	}

	t.Run("01_booking_blocks_account_update", func(t *testing.T) {
		booking := begin(t)
		if err := lock(booking); err != nil {
			t.Fatal(err)
		}

		closure := begin(t)
		expectBlocked(t, update(closure))
	})

	t.Run("02_account_update_blocks_booking", func(t *testing.T) {
		closure := begin(t)
		if err := update(closure); err != nil {
			t.Fatal(err)
		}

		booking := begin(t)
		expectBlocked(t, lock(booking))
	})

	t.Run("03_booking_rollback_releases_lock", func(t *testing.T) {
		booking := begin(t)
		if err := lock(booking); err != nil {
			t.Fatal(err)
		}

		if err := booking.Rollback(); err != nil {
			t.Fatal(err)
		}

		closure := begin(t)
		if err := update(closure); err != nil {
			t.Fatal(err)
		}
	})

	t.Run("04_account_rollback_releases_lock", func(t *testing.T) {
		closure := begin(t)
		if err := update(closure); err != nil {
			t.Fatal(err)
		}

		if err := closure.Rollback(); err != nil {
			t.Fatal(err)
		}

		booking := begin(t)
		if err := lock(booking); err != nil {
			t.Fatal(err)
		}
	})

	t.Run("05_parallel_booking_reads", func(t *testing.T) {
		first := begin(t)
		second := begin(t)

		if err := lock(first); err != nil {
			t.Fatal(err)
		}

		if err := lock(second); err != nil {
			t.Fatal(err)
		}
	})

	t.Run("06_booking_commit_releases_lock", func(t *testing.T) {
		booking := begin(t)
		if err := lock(booking); err != nil {
			t.Fatal(err)
		}

		if err := booking.Commit(); err != nil {
			t.Fatal(err)
		}

		closure := begin(t)
		if err := update(closure); err != nil {
			t.Fatal(err)
		}
	})

	var status string
	if err := db.QueryRowContext(ctx, `
        SELECT account_status FROM users WHERE id = $1
    `, userID).Scan(&status); err != nil {
		t.Fatal(err)
	}

	if status != "active" {
		t.Fatal("Persistent account status changed")
	}
}
