package recruitment

import (
	"context"
	"database/sql"
	"errors"
	"regexp"
	"testing"
	"time"

	"github.com/DATA-DOG/go-sqlmock"
)

func TestXPOutboxClaimNext(t *testing.T) {
	db, mock, err := sqlmock.New()
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()

	repo := NewSQLRepository(db)
	now := time.Now().UTC()

	mock.ExpectQuery(
		regexp.QuoteMeta("WITH candidate AS"),
	).
		WithArgs(int64(60)).
		WillReturnRows(
			sqlmock.NewRows([]string{
				"id",
				"hiring_outcome_id",
				"hiring_company_id",
				"candidate_id",
				"attempts",
				"locked_until",
			}).AddRow(1, 101, 7, 80, 1, now),
		)

	item, err := repo.ClaimNext(
		context.Background(),
		time.Minute,
	)
	if err != nil {
		t.Fatal(err)
	}

	if item == nil || item.ID != 1 {
		t.Fatalf("unexpected item: %+v", item)
	}

	if item.Attempts != 1 {
		t.Fatalf("expected attempt 1, got %d", item.Attempts)
	}

	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatal(err)
	}
}

func TestXPOutboxClaimEmpty(t *testing.T) {
	db, mock, err := sqlmock.New()
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()

	repo := NewSQLRepository(db)

	mock.ExpectQuery(
		regexp.QuoteMeta("WITH candidate AS"),
	).
		WithArgs(int64(60)).
		WillReturnError(sql.ErrNoRows)

	item, err := repo.ClaimNext(
		context.Background(),
		time.Minute,
	)

	if err != nil || item != nil {
		t.Fatalf("expected no item, got %+v, %v", item, err)
	}

	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatal(err)
	}
}

func TestXPOutboxMarkCompleted(t *testing.T) {
	db, mock, err := sqlmock.New()
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()

	repo := NewSQLRepository(db)

	mock.ExpectExec(
		regexp.QuoteMeta("UPDATE recruitment_xp_outbox"),
	).
		WithArgs(uint(1), 2).
		WillReturnResult(sqlmock.NewResult(0, 1))

	err = repo.MarkCompleted(
		context.Background(),
		XPOutboxItem{ID: 1, Attempts: 2},
	)
	if err != nil {
		t.Fatal(err)
	}

	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatal(err)
	}
}

func TestXPOutboxMarkFailed(t *testing.T) {
	db, mock, err := sqlmock.New()
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()

	repo := NewSQLRepository(db)

	mock.ExpectExec(
		regexp.QuoteMeta("UPDATE recruitment_xp_outbox"),
	).
		WithArgs(
			uint(1),
			2,
			"XP ledger unavailable",
		).
		WillReturnResult(sqlmock.NewResult(0, 1))

	err = repo.MarkFailed(
		context.Background(),
		XPOutboxItem{ID: 1, Attempts: 2},
		"XP ledger unavailable",
	)
	if err != nil {
		t.Fatal(err)
	}

	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatal(err)
	}
}

func TestXPOutboxRejectsLostClaim(t *testing.T) {
	db, mock, err := sqlmock.New()
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()

	repo := NewSQLRepository(db)

	mock.ExpectExec(
		regexp.QuoteMeta("UPDATE recruitment_xp_outbox"),
	).
		WithArgs(uint(1), 1).
		WillReturnResult(sqlmock.NewResult(0, 0))

	err = repo.MarkCompleted(
		context.Background(),
		XPOutboxItem{ID: 1, Attempts: 1},
	)

	if !errors.Is(err, ErrXPOutboxClaimLost) {
		t.Fatalf("expected lost claim, got %v", err)
	}

	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatal(err)
	}
}

func TestXPOutboxRejectsInvalidLease(t *testing.T) {
	db, _, err := sqlmock.New()
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()

	repo := NewSQLRepository(db)

	_, err = repo.ClaimNext(
		context.Background(),
		0,
	)

	if !errors.Is(err, ErrInvalidXPOutboxItem) {
		t.Fatalf("expected invalid item error, got %v", err)
	}
}
