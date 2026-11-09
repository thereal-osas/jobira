package bookings

import (
	"context"
	"database/sql"
	"errors"
	"regexp"
	"testing"

	"github.com/DATA-DOG/go-sqlmock"
)

func confirmWithProviderQuery() string {
	return regexp.QuoteMeta(`
		UPDATE bookings
		SET
			status = 'confirmed',
			provider_company_id = $2,
			updated_at = NOW()
		WHERE id = $1
		  AND status = 'pending'
	`)
}

func TestConfirmWithProviderSQL_SoloCleaner(t *testing.T) {
	repo, mock, _ := newRepositoryMock(t)

	mock.ExpectExec(confirmWithProviderQuery()).
		WithArgs(uint(10), nil).
		WillReturnResult(sqlmock.NewResult(0, 1))

	err := repo.ConfirmWithProvider(
		context.Background(),
		10,
		nil,
	)
	if err != nil {
		t.Fatalf("expected success, got %v", err)
	}

	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatal(err)
	}
}

func TestConfirmWithProviderSQL_Company(t *testing.T) {
	repo, mock, _ := newRepositoryMock(t)

	companyID := uint(25)

	mock.ExpectExec(confirmWithProviderQuery()).
		WithArgs(uint(10), &companyID).
		WillReturnResult(sqlmock.NewResult(0, 1))

	err := repo.ConfirmWithProvider(
		context.Background(),
		10,
		&companyID,
	)
	if err != nil {
		t.Fatalf("expected success, got %v", err)
	}

	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatal(err)
	}
}

func TestConfirmWithProviderSQL_AlreadyConfirmed(t *testing.T) {
	repo, mock, _ := newRepositoryMock(t)

	mock.ExpectExec(confirmWithProviderQuery()).
		WithArgs(uint(10), nil).
		WillReturnResult(sqlmock.NewResult(0, 0))

	err := repo.ConfirmWithProvider(
		context.Background(),
		10,
		nil,
	)

	if !errors.Is(err, ErrBookingConflict) {
		t.Fatalf("expected ErrBookingConflict, got %v", err)
	}

	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatal(err)
	}
}

func TestConfirmWithProviderSQL_DatabaseError(t *testing.T) {
	repo, mock, _ := newRepositoryMock(t)

	expected := errors.New("database unavailable")

	mock.ExpectExec(confirmWithProviderQuery()).
		WithArgs(uint(10), nil).
		WillReturnError(expected)

	err := repo.ConfirmWithProvider(
		context.Background(),
		10,
		nil,
	)

	if !errors.Is(err, expected) {
		t.Fatalf("expected database error, got %v", err)
	}

	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatal(err)
	}
}

func TestConfirmWithProviderSQL_InvalidBookingID(t *testing.T) {
	repo, mock, _ := newRepositoryMock(t)

	err := repo.ConfirmWithProvider(
		context.Background(),
		0,
		nil,
	)

	if !errors.Is(err, ErrInvalidInput) {
		t.Fatalf("expected ErrInvalidInput, got %v", err)
	}

	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatal(err)
	}
}

func TestConfirmWithProviderSQL_RowsAffectedError(t *testing.T) {
	repo, mock, _ := newRepositoryMock(t)

	mock.ExpectExec(confirmWithProviderQuery()).
		WithArgs(uint(10), nil).
		WillReturnResult(sqlmock.NewErrorResult(
			errors.New("rows affected unavailable"),
		))

	err := repo.ConfirmWithProvider(
		context.Background(),
		10,
		nil,
	)

	if err == nil {
		t.Fatal("expected rows affected error")
	}

	if errors.Is(err, ErrBookingConflict) {
		t.Fatalf("expected database result error, got %v", err)
	}

	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatal(err)
	}
}

// Keep database/sql imported for future transaction tests.
var _ = sql.ErrNoRows
