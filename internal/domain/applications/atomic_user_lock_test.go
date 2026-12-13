package applications

import (
	"context"
	"database/sql"
	"errors"
	"testing"
	"time"

	"github.com/DATA-DOG/go-sqlmock"
	"github.com/lib/pq"
)

func TestAtomicUserLockSecurity_ExistingCleaner(t *testing.T) {
	db, mock, err := sqlmock.New()
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()

	expected := errors.New("stop after successful user lock")

	mock.ExpectBegin()

	mock.ExpectQuery(`SELECT client_id, status, requires_right_to_work FROM jobs WHERE id = \$1 FOR UPDATE`).
		WithArgs(10).
		WillReturnRows(
			sqlmock.NewRows([]string{"client_id", "status", "requires_right_to_work"}).
				AddRow(30, "open", false),
		)

	mock.ExpectQuery(`SELECT role, COALESCE\(account_family, ''\), account_status FROM users WHERE id = \$1 FOR SHARE`).
		WithArgs(20).
		WillReturnRows(
			sqlmock.NewRows([]string{"role", "account_family", "account_status"}).AddRow("cleaner", "solo", "active"),
		)

	mock.ExpectExec(`INSERT INTO user_usage`).
		WillReturnError(expected)

	mock.ExpectRollback()

	application := validAtomicApplication()

	err = NewSQLRepository(db).CreateWithApplicationUsage(
		context.Background(),
		application,
		allowAtomicApplication,
	)

	if !errors.Is(err, expected) {
		t.Fatalf("Expected post-lock sentinel, got %v", err)
	}

	assertAtomicApplicationUnchanged(t, application)

	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatal(err)
	}
}

func TestAtomicUserLockSecurity_MissingCleaner(t *testing.T) {
	db, mock, err := sqlmock.New()
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()

	mock.ExpectBegin()

	mock.ExpectQuery(`SELECT client_id, status, requires_right_to_work FROM jobs WHERE id = \$1 FOR UPDATE`).
		WithArgs(10).
		WillReturnRows(
			sqlmock.NewRows([]string{"client_id", "status", "requires_right_to_work"}).
				AddRow(30, "open", false),
		)

	mock.ExpectQuery(`SELECT role, COALESCE\(account_family, ''\), account_status FROM users WHERE id = \$1 FOR SHARE`).
		WithArgs(20).
		WillReturnRows(sqlmock.NewRows([]string{"role", "account_family", "account_status"}))

	mock.ExpectRollback()

	application := validAtomicApplication()

	err = NewSQLRepository(db).CreateWithApplicationUsage(
		context.Background(),
		application,
		allowAtomicApplication,
	)

	if !errors.Is(err, ErrInvalidInput) {
		t.Fatalf("Expected invalid input, got %v", err)
	}

	assertAtomicApplicationUnchanged(t, application)

	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatal(err)
	}
}

func TestAtomicUserLockSecurity_DatabaseFailure(t *testing.T) {
	db, mock, err := sqlmock.New()
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()

	expected := errors.New("user lock database failure")

	mock.ExpectBegin()

	mock.ExpectQuery(`SELECT client_id, status, requires_right_to_work FROM jobs WHERE id = \$1 FOR UPDATE`).
		WithArgs(10).
		WillReturnRows(
			sqlmock.NewRows([]string{"client_id", "status", "requires_right_to_work"}).
				AddRow(30, "open", false),
		)

	mock.ExpectQuery(`SELECT role, COALESCE\(account_family, ''\), account_status FROM users WHERE id = \$1 FOR SHARE`).
		WithArgs(20).
		WillReturnError(expected)

	mock.ExpectRollback()

	application := validAtomicApplication()

	err = NewSQLRepository(db).CreateWithApplicationUsage(
		context.Background(),
		application,
		allowAtomicApplication,
	)

	if !errors.Is(err, expected) {
		t.Fatalf("Expected lock failure, got %v", err)
	}

	assertAtomicApplicationUnchanged(t, application)

	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatal(err)
	}
}

func atomicUserLockAssertTimeout(t *testing.T, err error) {
	t.Helper()

	var pgErr *pq.Error

	if !errors.As(err, &pgErr) || string(pgErr.Code) != "55P03" {
		t.Fatalf("Expected PostgreSQL lock timeout 55P03, got %v", err)
	}
}

func TestAtomicUserLockSecurity_WriterBlocksApplication(t *testing.T) {
	db, ctx := openAtomicConcurrencyDB(t)

	writer, err := db.BeginTx(ctx, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer writer.Rollback()

	var id uint

	err = writer.QueryRowContext(ctx,
		`SELECT id FROM users WHERE id = $1 FOR UPDATE`,
		20,
	).Scan(&id)

	if err != nil {
		t.Fatal(err)
	}

	reader, err := db.BeginTx(ctx, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer reader.Rollback()

	if _, err := reader.ExecContext(ctx,
		`SET LOCAL lock_timeout = '250ms'`,
	); err != nil {
		t.Fatal(err)
	}

	err = reader.QueryRowContext(ctx,
		`SELECT id FROM users WHERE id = $1 FOR KEY SHARE`,
		20,
	).Scan(&id)

	atomicUserLockAssertTimeout(t, err)

	if err := reader.Rollback(); err != nil {
		t.Fatal(err)
	}

	if err := writer.Commit(); err != nil {
		t.Fatal(err)
	}

	application := atomicLiveApplication(10)

	if err := NewSQLRepository(db).CreateWithApplicationUsage(
		ctx,
		application,
		atomicLiveAllow,
	); err != nil {
		t.Fatalf("Application failed after lock release: %v", err)
	}
}

func TestAtomicUserLockSecurity_ApplicationBlocksWriter(t *testing.T) {
	db, ctx := openAtomicConcurrencyDB(t)

	entered := make(chan struct{})
	release := make(chan struct{})
	result := make(chan error, 1)

	released := false

	defer func() {
		if !released {
			close(release)
		}
	}()

	application := atomicLiveApplication(10)

	checker := func(
		ctx context.Context,
		tx *sql.Tx,
		userID uint,
	) error {
		close(entered)

		select {
		case <-release:
			return nil
		case <-ctx.Done():
			return ctx.Err()
		}
	}

	go func() {
		result <- NewSQLRepository(db).CreateWithApplicationUsage(
			ctx,
			application,
			checker,
		)
	}()

	select {
	case <-entered:
	case err := <-result:
		t.Fatalf("Application exited before access check: %v", err)
	case <-time.After(5 * time.Second):
		t.Fatal("Application did not reach access check")
	}

	writer, err := db.BeginTx(ctx, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer writer.Rollback()

	if _, err := writer.ExecContext(ctx,
		`SET LOCAL lock_timeout = '250ms'`,
	); err != nil {
		t.Fatal(err)
	}

	var id uint

	err = writer.QueryRowContext(ctx,
		`SELECT id FROM users WHERE id = $1 FOR UPDATE`,
		20,
	).Scan(&id)

	atomicUserLockAssertTimeout(t, err)

	if err := writer.Rollback(); err != nil {
		t.Fatal(err)
	}

	close(release)
	released = true

	select {
	case err := <-result:
		if err != nil {
			t.Fatal(err)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("Application did not complete")
	}

	retry, err := db.BeginTx(ctx, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer retry.Rollback()

	if err := retry.QueryRowContext(ctx,
		`SELECT id FROM users WHERE id = $1 FOR UPDATE`,
		20,
	).Scan(&id); err != nil {
		t.Fatalf("Writer failed after application commit: %v", err)
	}

	if err := retry.Commit(); err != nil {
		t.Fatal(err)
	}
}
