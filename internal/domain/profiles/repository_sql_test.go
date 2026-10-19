package profiles

import (
	"context"
	"errors"
	"regexp"
	"testing"

	"github.com/DATA-DOG/go-sqlmock"
)

func TestSQLRepository_UpdateAvailabilityStatus_Success(t *testing.T) {
	db, mock, err := sqlmock.New()
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()

	repo := NewSQLRepository(db)

	mock.ExpectExec(regexp.QuoteMeta(`
		UPDATE cleaner_profiles
		SET
			availability_status = $1,
			updated_at = $2
		WHERE user_id = $3
	`)).
		WithArgs(
			"weekends_only",
			sqlmock.AnyArg(),
			uint(7),
		).
		WillReturnResult(
			sqlmock.NewResult(0, 1),
		)

	err = repo.UpdateAvailabilityStatus(
		context.Background(),
		7,
		"weekends_only",
	)

	if err != nil {
		t.Fatalf("expected no error, got %v", err)
	}

	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatalf(
			"unfulfilled SQL expectations: %v",
			err,
		)
	}
}

func TestSQLRepository_UpdateAvailabilityStatus_ProfileNotFound(t *testing.T) {
	db, mock, err := sqlmock.New()
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()

	repo := NewSQLRepository(db)

	mock.ExpectExec(regexp.QuoteMeta(`
		UPDATE cleaner_profiles
		SET
			availability_status = $1,
			updated_at = $2
		WHERE user_id = $3
	`)).
		WithArgs(
			"full_time",
			sqlmock.AnyArg(),
			uint(999),
		).
		WillReturnResult(
			sqlmock.NewResult(0, 0),
		)

	err = repo.UpdateAvailabilityStatus(
		context.Background(),
		999,
		"full_time",
	)

	if !errors.Is(err, ErrProfileNotFound) {
		t.Fatalf(
			"expected ErrProfileNotFound, got %v",
			err,
		)
	}

	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatalf(
			"unfulfilled SQL expectations: %v",
			err,
		)
	}
}

func TestSQLRepository_UpdateAvailabilityStatus_DatabaseError(t *testing.T) {
	db, mock, err := sqlmock.New()
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()

	repo := NewSQLRepository(db)

	expectedErr := errors.New("database failed")

	mock.ExpectExec(regexp.QuoteMeta(`
		UPDATE cleaner_profiles
		SET
			availability_status = $1,
			updated_at = $2
		WHERE user_id = $3
	`)).
		WithArgs(
			"not_available",
			sqlmock.AnyArg(),
			uint(7),
		).
		WillReturnError(expectedErr)

	err = repo.UpdateAvailabilityStatus(
		context.Background(),
		7,
		"not_available",
	)

	if !errors.Is(err, expectedErr) {
		t.Fatalf(
			"expected database error %v, got %v",
			expectedErr,
			err,
		)
	}

	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatalf(
			"unfulfilled SQL expectations: %v",
			err,
		)
	}
}
