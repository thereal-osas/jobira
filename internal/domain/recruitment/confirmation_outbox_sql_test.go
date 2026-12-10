package recruitment

import (
	"context"
	"database/sql"
	"errors"
	"testing"
	"time"

	"github.com/DATA-DOG/go-sqlmock"
)

func newOutboxTestRepository(t *testing.T) (
	*SQLRepository,
	sqlmock.Sqlmock,
	func(),
) {
	t.Helper()

	database, mock, err := sqlmock.New()
	if err != nil {
		t.Fatalf("create mock database: %v", err)
	}

	return NewSQLRepository(database), mock, func() {
		database.Close()
	}
}

func confirmedOutboxRows() *sqlmock.Rows {
	now := time.Now().UTC()

	return sqlmock.NewRows([]string{
		"id",
		"application_id",
		"job_id",
		"hiring_company_id",
		"candidate_id",
		"employment_type",
		"status",
		"confirmed_by",
		"confirmed_at",
		"created_at",
		"updated_at",
	}).AddRow(
		int64(101),
		int64(25),
		int64(40),
		int64(7),
		int64(80),
		"full_time",
		"confirmed",
		int64(12),
		now,
		now,
		now,
	)
}

func expectOutboxConfirmation(
	mock sqlmock.Sqlmock,
) {
	mock.ExpectQuery(
		`INSERT INTO recruitment_hiring_outcomes`,
	).
		WithArgs(
			uint(25),
			uint(7),
			uint(12),
			EmploymentFullTime,
		).
		WillReturnRows(confirmedOutboxRows())
}

func TestConfirmAcceptedHireWithOutboxSuccess(t *testing.T) {
	repo, mock, cleanup := newOutboxTestRepository(t)
	defer cleanup()

	mock.ExpectBegin()

	expectOutboxConfirmation(mock)

	mock.ExpectExec(
		`INSERT INTO recruitment_xp_outbox`,
	).
		WithArgs(uint(101), uint(7), uint(80)).
		WillReturnResult(sqlmock.NewResult(1, 1))

	mock.ExpectCommit()

	outcome, err := repo.ConfirmAcceptedHireWithOutbox(
		context.Background(),
		25,
		7,
		12,
		EmploymentFullTime,
	)

	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	if outcome == nil {
		t.Fatal("expected confirmed outcome")
	}

	if outcome.ID != 101 ||
		outcome.ApplicationID != 25 ||
		outcome.HiringCompanyID != 7 ||
		outcome.CandidateID != 80 {
		t.Fatalf("unexpected outcome: %+v", outcome)
	}

	if outcome.Status != StatusConfirmed {
		t.Fatalf("expected confirmed status, got %s", outcome.Status)
	}

	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatal(err)
	}
}

func TestConfirmAcceptedHireWithOutboxConfirmationRejected(t *testing.T) {
	repo, mock, cleanup := newOutboxTestRepository(t)
	defer cleanup()

	mock.ExpectBegin()

	mock.ExpectQuery(
		`INSERT INTO recruitment_hiring_outcomes`,
	).
		WithArgs(
			uint(25),
			uint(7),
			uint(12),
			EmploymentFullTime,
		).
		WillReturnError(sql.ErrNoRows)

	mock.ExpectRollback()

	outcome, err := repo.ConfirmAcceptedHireWithOutbox(
		context.Background(),
		25,
		7,
		12,
		EmploymentFullTime,
	)

	if !errors.Is(err, ErrHireNotConfirmable) {
		t.Fatalf("expected ErrHireNotConfirmable, got %v", err)
	}

	if outcome != nil {
		t.Fatal("expected nil outcome")
	}

	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatal(err)
	}
}

func TestConfirmAcceptedHireWithOutboxInsertFailureRollsBack(t *testing.T) {
	repo, mock, cleanup := newOutboxTestRepository(t)
	defer cleanup()

	outboxErr := errors.New("outbox insert failed")

	mock.ExpectBegin()

	expectOutboxConfirmation(mock)

	mock.ExpectExec(
		`INSERT INTO recruitment_xp_outbox`,
	).
		WithArgs(uint(101), uint(7), uint(80)).
		WillReturnError(outboxErr)

	mock.ExpectRollback()

	outcome, err := repo.ConfirmAcceptedHireWithOutbox(
		context.Background(),
		25,
		7,
		12,
		EmploymentFullTime,
	)

	if !errors.Is(err, outboxErr) {
		t.Fatalf("expected outbox error, got %v", err)
	}

	if outcome != nil {
		t.Fatal("failed transaction must not return outcome")
	}

	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatal(err)
	}
}

func TestConfirmAcceptedHireWithOutboxCommitFailure(t *testing.T) {
	repo, mock, cleanup := newOutboxTestRepository(t)
	defer cleanup()

	commitErr := errors.New("commit failed")

	mock.ExpectBegin()

	expectOutboxConfirmation(mock)

	mock.ExpectExec(
		`INSERT INTO recruitment_xp_outbox`,
	).
		WithArgs(uint(101), uint(7), uint(80)).
		WillReturnResult(sqlmock.NewResult(1, 1))

	mock.ExpectCommit().WillReturnError(commitErr)

	outcome, err := repo.ConfirmAcceptedHireWithOutbox(
		context.Background(),
		25,
		7,
		12,
		EmploymentFullTime,
	)

	if !errors.Is(err, commitErr) {
		t.Fatalf("expected commit error, got %v", err)
	}

	if outcome != nil {
		t.Fatal("failed commit must not return success")
	}

	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatal(err)
	}
}

func TestConfirmAcceptedHireWithOutboxBeginFailure(t *testing.T) {
	repo, mock, cleanup := newOutboxTestRepository(t)
	defer cleanup()

	beginErr := errors.New("cannot begin transaction")

	mock.ExpectBegin().WillReturnError(beginErr)

	outcome, err := repo.ConfirmAcceptedHireWithOutbox(
		context.Background(),
		25,
		7,
		12,
		EmploymentFullTime,
	)

	if !errors.Is(err, beginErr) {
		t.Fatalf("expected begin error, got %v", err)
	}

	if outcome != nil {
		t.Fatal("expected nil outcome")
	}

	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatal(err)
	}
}

func TestConfirmAcceptedHireWithOutboxInvalidInput(t *testing.T) {
	repo, mock, cleanup := newOutboxTestRepository(t)
	defer cleanup()

	tests := []struct {
		name        string
		application uint
		company     uint
		actor       uint
		employment  EmploymentType
	}{
		{"missing application", 0, 7, 12, EmploymentFullTime},
		{"missing company", 25, 0, 12, EmploymentFullTime},
		{"missing actor", 25, 7, 0, EmploymentFullTime},
		{"invalid employment", 25, 7, 12, EmploymentType("shift")},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			outcome, err := repo.ConfirmAcceptedHireWithOutbox(
				context.Background(),
				tt.application,
				tt.company,
				tt.actor,
				tt.employment,
			)

			if !errors.Is(err, ErrInvalidOutcome) {
				t.Fatalf("expected ErrInvalidOutcome, got %v", err)
			}

			if outcome != nil {
				t.Fatal("expected nil outcome")
			}
		})
	}

	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatal(err)
	}
}
