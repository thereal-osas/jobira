package jobs

import (
	"context"
	"errors"
	"testing"

	"github.com/DATA-DOG/go-sqlmock"
	"github.com/lib/pq"
)

func transactionTestJob() *Job {
	key := "transaction-test-001"
	hash := "original-request-fingerprint"

	return &Job{
		ClientID:               5,
		Title:                  "Office cleaner",
		Description:            "Weekly office cleaning",
		Location:               "London",
		JobType:                "commercial",
		ListingType:            "shift",
		Budget:                 100,
		IdempotencyKey:         &key,
		IdempotencyRequestHash: &hash,
	}
}

func expectTransactionJobInsert(
	mock sqlmock.Sqlmock,
	jobID int64,
) {
	mock.ExpectQuery(`INSERT INTO jobs`).
		WithArgs(
			uint(5),
			nil,
			nil,
			"Office cleaner",
			"Weekly office cleaning",
			"London",
			nil,
			nil,
			"commercial",
			"shift",
			100,
			StatusOpen,
			sqlmock.AnyArg(),
			sqlmock.AnyArg(),
			nil,
			"transaction-test-001",
			"original-request-fingerprint",
		).
		WillReturnRows(
			sqlmock.NewRows([]string{"id"}).AddRow(jobID),
		)
}

func TestCreateWithPostingUsageCommit(t *testing.T) {
	db, mock := newJobsSQLMock(t)
	repo := NewSQLRepository(db)
	job := transactionTestJob()

	mock.ExpectBegin()
	expectTransactionJobInsert(mock, 101)

	mock.ExpectExec(`INSERT INTO user_usage`).
		WillReturnResult(sqlmock.NewResult(0, 1))

	mock.ExpectExec(`UPDATE user_usage`).
		WillReturnResult(sqlmock.NewResult(0, 1))

	mock.ExpectExec(`INSERT INTO user_daily_access`).
		WillReturnResult(sqlmock.NewResult(0, 1))

	mock.ExpectExec(`UPDATE user_daily_access`).
		WillReturnResult(sqlmock.NewResult(0, 1))

	mock.ExpectCommit()

	err := repo.CreateWithPostingUsage(
		context.Background(),
		job,
		true,
		true,
	)
	if err != nil {
		t.Fatalf("expected successful transaction, got %v", err)
	}

	if job.ID != 101 {
		t.Fatalf("expected job ID 101, got %d", job.ID)
	}

	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatal(err)
	}
}

func TestCreateWithPostingUsageInsertFailureRollsBack(t *testing.T) {
	db, mock := newJobsSQLMock(t)
	repo := NewSQLRepository(db)
	job := transactionTestJob()

	mock.ExpectBegin()

	mock.ExpectQuery(`INSERT INTO jobs`).
		WillReturnError(errors.New("job insert failed"))

	mock.ExpectRollback()

	err := repo.CreateWithPostingUsage(
		context.Background(),
		job,
		true,
		true,
	)

	if err == nil {
		t.Fatal("expected insert failure")
	}

	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatal(err)
	}
}

func TestCreateWithPostingUsageCounterFailureRollsBack(t *testing.T) {
	db, mock := newJobsSQLMock(t)
	repo := NewSQLRepository(db)
	job := transactionTestJob()

	mock.ExpectBegin()
	expected := errors.New("daily counter failed")
	expectTransactionJobInsert(mock, 102)

	mock.ExpectExec(`INSERT INTO user_usage`).
		WillReturnResult(sqlmock.NewResult(0, 1))

	mock.ExpectExec(`UPDATE user_usage`).
		WillReturnResult(sqlmock.NewResult(0, 1))

	mock.ExpectExec(`INSERT INTO user_daily_access`).
		WillReturnResult(sqlmock.NewResult(0, 1))

	mock.ExpectExec(`UPDATE user_daily_access`).
		WillReturnError(expected)

	mock.ExpectRollback()

	err := repo.CreateWithPostingUsage(
		context.Background(),
		job,
		true,
		true,
	)

	if !errors.Is(err, expected) {
		t.Fatalf("expected daily counter failure, got %v", err)
	}

	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatal(err)
	}
}

func TestCreateWithPostingUsageDuplicateKeyRollsBack(t *testing.T) {
	db, mock := newJobsSQLMock(t)
	repo := NewSQLRepository(db)
	job := transactionTestJob()

	mock.ExpectBegin()

	mock.ExpectQuery(`INSERT INTO jobs`).
		WillReturnError(&pq.Error{
			Code:       "23505",
			Constraint: "idx_jobs_client_idempotency",
		})

	mock.ExpectRollback()

	err := repo.CreateWithPostingUsage(
		context.Background(),
		job,
		true,
		true,
	)

	var pqErr *pq.Error
	if !errors.As(err, &pqErr) {
		t.Fatalf("expected PostgreSQL error, got %v", err)
	}

	if string(pqErr.Code) != "23505" {
		t.Fatalf("expected 23505, got %s", pqErr.Code)
	}

	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatal(err)
	}
}
