package recruitment

import (
	"context"
	"errors"
	"testing"

	"github.com/DATA-DOG/go-sqlmock"
)

func TestCountConfirmedHiresForCandidate_DistinctVacancies(t *testing.T) {
	database, mock, err := sqlmock.New()
	if err != nil {
		t.Fatal(err)
	}
	defer database.Close()

	repo := NewSQLRepository(database)

	mock.ExpectQuery(`SELECT COUNT\(DISTINCT job_id\)`).
		WithArgs(uint(10), uint(20)).
		WillReturnRows(
			sqlmock.NewRows([]string{"count"}).
				AddRow(2),
		)

	count, err := repo.CountConfirmedHiresForCandidate(
		context.Background(),
		10,
		20,
	)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	if count != 2 {
		t.Fatalf("expected 2 distinct vacancies, got %d", count)
	}

	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatal(err)
	}
}

func TestCountConfirmedHiresForCandidate_InvalidIDs(t *testing.T) {
	database, _, err := sqlmock.New()
	if err != nil {
		t.Fatal(err)
	}
	defer database.Close()

	repo := NewSQLRepository(database)

	tests := []struct {
		name        string
		companyID   uint
		candidateID uint
	}{
		{"missing company", 0, 20},
		{"missing candidate", 10, 0},
		{"both missing", 0, 0},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			_, err := repo.CountConfirmedHiresForCandidate(
				context.Background(),
				tt.companyID,
				tt.candidateID,
			)

			if !errors.Is(err, ErrInvalidOutcome) {
				t.Fatalf(
					"expected ErrInvalidOutcome, got %v",
					err,
				)
			}
		})
	}
}

func TestCountConfirmedHiresForCandidate_DatabaseError(t *testing.T) {
	database, mock, err := sqlmock.New()
	if err != nil {
		t.Fatal(err)
	}
	defer database.Close()

	repo := NewSQLRepository(database)

	expectedErr := errors.New("database unavailable")

	mock.ExpectQuery(`SELECT COUNT\(DISTINCT job_id\)`).
		WithArgs(uint(10), uint(20)).
		WillReturnError(expectedErr)

	_, err = repo.CountConfirmedHiresForCandidate(
		context.Background(),
		10,
		20,
	)

	if !errors.Is(err, expectedErr) {
		t.Fatalf("expected database error, got %v", err)
	}

	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatal(err)
	}
}
