
package recruitment

import (
	"context"
	"database/sql"
	"errors"
	"testing"
	"time"

	"github.com/DATA-DOG/go-sqlmock"
)

func newRecruitmentRepositoryMock(
	t *testing.T,
) (*SQLRepository, sqlmock.Sqlmock) {
	t.Helper()

	db, mock, err := sqlmock.New()
	if err != nil {
		t.Fatalf("sqlmock.New: %v", err)
	}

	t.Cleanup(func() {
		_ = db.Close()
	})

	return NewSQLRepository(db), mock
}

func TestSQLRepositoryCreate(t *testing.T) {
	repo, mock := newRecruitmentRepositoryMock(t)

	outcome := validOutcome()
	now := time.Now()

	mock.ExpectQuery(
		"INSERT INTO recruitment_hiring_outcomes",
	).
		WithArgs(
			outcome.ApplicationID,
			outcome.JobID,
			outcome.HiringCompanyID,
			outcome.CandidateID,
			outcome.EmploymentType,
			outcome.Status,
			nil,
			nil,
		).
		WillReturnRows(
			sqlmock.NewRows(
				[]string{"id", "created_at", "updated_at"},
			).AddRow(1, now, now),
		)

	err := repo.Create(context.Background(), &outcome)
	if err != nil {
		t.Fatalf("Create: %v", err)
	}

	if outcome.ID != 1 {
		t.Fatalf("expected ID 1, got %d", outcome.ID)
	}

	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatal(err)
	}
}

func TestSQLRepositoryCreateInvalid(t *testing.T) {
	repo, mock := newRecruitmentRepositoryMock(t)

	err := repo.Create(context.Background(), nil)
	if !errors.Is(err, ErrInvalidOutcome) {
		t.Fatalf("expected ErrInvalidOutcome, got %v", err)
	}

	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatal(err)
	}
}

func TestSQLRepositoryGetByIDNotFound(t *testing.T) {
	repo, mock := newRecruitmentRepositoryMock(t)

	mock.ExpectQuery(
		"FROM recruitment_hiring_outcomes",
	).
		WithArgs(uint(123)).
		WillReturnError(sql.ErrNoRows)

	_, err := repo.GetByID(context.Background(), 123)
	if !errors.Is(err, ErrOutcomeNotFound) {
		t.Fatalf("expected ErrOutcomeNotFound, got %v", err)
	}

	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatal(err)
	}
}

func TestSQLRepositoryCountConfirmedHires(t *testing.T) {
	repo, mock := newRecruitmentRepositoryMock(t)

	mock.ExpectQuery(
		"SELECT COUNT",
	).
		WithArgs(uint(30)).
		WillReturnRows(
			sqlmock.NewRows([]string{"count"}).AddRow(3),
		)

	count, err := repo.CountConfirmedHires(
		context.Background(),
		30,
	)
	if err != nil {
		t.Fatal(err)
	}

	if count != 3 {
		t.Fatalf("expected 3, got %d", count)
	}

	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatal(err)
	}
}

func TestSQLRepositoryCountConfirmedHiresForCandidate(t *testing.T) {
	repo, mock := newRecruitmentRepositoryMock(t)

	mock.ExpectQuery(
		"SELECT COUNT",
	).
		WithArgs(uint(30), uint(40)).
		WillReturnRows(
			sqlmock.NewRows([]string{"count"}).AddRow(2),
		)

	count, err := repo.CountConfirmedHiresForCandidate(
		context.Background(),
		30,
		40,
	)
	if err != nil {
		t.Fatal(err)
	}

	if count != 2 {
		t.Fatalf("expected 2, got %d", count)
	}

	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatal(err)
	}
}

