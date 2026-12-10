package bookings

import (
	"context"
	"errors"
	"testing"

	"github.com/DATA-DOG/go-sqlmock"
)

func TestCompanyCompletedPlacements_Success(t *testing.T) {
	repo, mock, _ := newRepositoryMock(t)

	mock.ExpectQuery(
		`SELECT COUNT\(\*\)\s+FROM bookings`,
	).
		WithArgs(uint(25)).
		WillReturnRows(
			sqlmock.NewRows([]string{"count"}).
				AddRow(3),
		)

	count, err := repo.CountCompanyCompletedPlacements(
		context.Background(),
		25,
	)

	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	if count != 3 {
		t.Fatalf("expected 3 placements, got %d", count)
	}

	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatal(err)
	}
}

func TestCompanyCompletedPlacements_InvalidID(t *testing.T) {
	repo, mock, _ := newRepositoryMock(t)

	_, err := repo.CountCompanyCompletedPlacements(
		context.Background(),
		0,
	)

	if !errors.Is(err, ErrInvalidInput) {
		t.Fatalf("expected ErrInvalidInput, got %v", err)
	}

	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatal(err)
	}
}

func TestCompanyCompletedPlacements_DatabaseError(t *testing.T) {
	repo, mock, _ := newRepositoryMock(t)

	expected := errors.New("database unavailable")

	mock.ExpectQuery(
		`SELECT COUNT\(\*\)\s+FROM bookings`,
	).
		WithArgs(uint(25)).
		WillReturnError(expected)

	_, err := repo.CountCompanyCompletedPlacements(
		context.Background(),
		25,
	)

	if !errors.Is(err, expected) {
		t.Fatalf("expected database error, got %v", err)
	}

	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatal(err)
	}
}
