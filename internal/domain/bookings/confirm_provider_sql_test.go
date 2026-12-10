package bookings

import (
	"context"
	"database/sql"
	"errors"
	"regexp"
	"testing"
	"time"

	"github.com/DATA-DOG/go-sqlmock"
)

func confirmBookingLockQuery() string {
	return regexp.QuoteMeta(`
        SELECT status, cleaner_id, scheduled_at, scheduled_end_at
        FROM bookings
        WHERE id = $1
        FOR UPDATE
    `)
}

func confirmAgreementLockQuery() string {
	return regexp.QuoteMeta(`
        SELECT client_approved_at, cleaner_approved_at
        FROM booking_rate_agreements
        WHERE booking_id = $1
        FOR UPDATE
    `)
}

func confirmWithProviderQuery() string {
	return regexp.QuoteMeta(`
        UPDATE bookings
        SET status = 'confirmed',
            provider_company_id = $2,
            updated_at = NOW()
        WHERE id = $1
          AND status = 'pending'
    `)
}

func expectPendingBooking(
	mock sqlmock.Sqlmock,
	bookingID uint,
) {
	mock.ExpectBegin()

	mock.ExpectQuery(confirmBookingLockQuery()).
		WithArgs(bookingID).
		WillReturnRows(
			sqlmock.NewRows([]string{
				"status",
				"cleaner_id",
				"scheduled_at",
				"scheduled_end_at",
			}).AddRow("pending", 20, nil, nil),
		)
}

func expectApprovedAgreement(
	mock sqlmock.Sqlmock,
	bookingID uint,
) {
	now := time.Now()

	mock.ExpectQuery(confirmAgreementLockQuery()).
		WithArgs(bookingID).
		WillReturnRows(
			sqlmock.NewRows([]string{
				"client_approved_at",
				"cleaner_approved_at",
			}).AddRow(now, now),
		)
}

func TestConfirmWithProviderSQL_SoloCleaner(t *testing.T) {
	repo, mock, _ := newRepositoryMock(t)

	expectPendingBooking(mock, 10)
	expectApprovedAgreement(mock, 10)

	mock.ExpectExec(confirmWithProviderQuery()).
		WithArgs(uint(10), nil).
		WillReturnResult(sqlmock.NewResult(0, 1))

	mock.ExpectCommit()

	err := repo.ConfirmWithProvider(
		context.Background(), 10, nil,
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

	expectPendingBooking(mock, 10)
	expectApprovedAgreement(mock, 10)

	mock.ExpectExec(confirmWithProviderQuery()).
		WithArgs(uint(10), &companyID).
		WillReturnResult(sqlmock.NewResult(0, 1))

	mock.ExpectCommit()

	err := repo.ConfirmWithProvider(
		context.Background(), 10, &companyID,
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

	mock.ExpectBegin()

	mock.ExpectQuery(confirmBookingLockQuery()).
		WithArgs(uint(10)).
		WillReturnRows(
			sqlmock.NewRows([]string{
				"status",
				"cleaner_id",
				"scheduled_at",
				"scheduled_end_at",
			}).AddRow("confirmed", 20, nil, nil),
		)

	mock.ExpectRollback()

	err := repo.ConfirmWithProvider(
		context.Background(), 10, nil,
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

	expectPendingBooking(mock, 10)
	expectApprovedAgreement(mock, 10)

	mock.ExpectExec(confirmWithProviderQuery()).
		WithArgs(uint(10), nil).
		WillReturnError(expected)

	mock.ExpectRollback()

	err := repo.ConfirmWithProvider(
		context.Background(), 10, nil,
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
		context.Background(), 0, nil,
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

	expected := errors.New("rows affected unavailable")

	expectPendingBooking(mock, 10)
	expectApprovedAgreement(mock, 10)

	mock.ExpectExec(confirmWithProviderQuery()).
		WithArgs(uint(10), nil).
		WillReturnResult(sqlmock.NewErrorResult(expected))

	mock.ExpectRollback()

	err := repo.ConfirmWithProvider(
		context.Background(), 10, nil,
	)

	if !errors.Is(err, expected) {
		t.Fatalf("expected rows affected error, got %v", err)
	}

	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatal(err)
	}
}

func TestConfirmWithProviderSQL_MissingAgreement(t *testing.T) {
	repo, mock, _ := newRepositoryMock(t)

	expectPendingBooking(mock, 10)

	mock.ExpectQuery(confirmAgreementLockQuery()).
		WithArgs(uint(10)).
		WillReturnError(sql.ErrNoRows)

	mock.ExpectRollback()

	err := repo.ConfirmWithProvider(
		context.Background(), 10, nil,
	)

	if !errors.Is(err, ErrAgreementNotApproved) {
		t.Fatalf("expected ErrAgreementNotApproved, got %v", err)
	}

	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatal(err)
	}
}

func TestConfirmWithProviderSQL_OnlyClientApproved(t *testing.T) {
	repo, mock, _ := newRepositoryMock(t)

	expectPendingBooking(mock, 10)

	mock.ExpectQuery(confirmAgreementLockQuery()).
		WithArgs(uint(10)).
		WillReturnRows(
			sqlmock.NewRows([]string{
				"client_approved_at",
				"cleaner_approved_at",
			}).AddRow(time.Now(), nil),
		)

	mock.ExpectRollback()

	err := repo.ConfirmWithProvider(
		context.Background(), 10, nil,
	)

	if !errors.Is(err, ErrAgreementNotApproved) {
		t.Fatalf("expected ErrAgreementNotApproved, got %v", err)
	}

	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatal(err)
	}
}
