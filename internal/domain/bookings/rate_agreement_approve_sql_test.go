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

func newRateAgreementSQLMock(t *testing.T) (
	*SQLRateAgreementRepository,
	sqlmock.Sqlmock,
) {
	t.Helper()

	db, mock, err := sqlmock.New()
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = db.Close() })

	return NewSQLRateAgreementRepository(db), mock
}

func approvalBookingQuery() string {
	return regexp.QuoteMeta(`
        SELECT status, client_id, cleaner_id
        FROM bookings
        WHERE id = $1
        FOR UPDATE
    `)
}

func approvalAgreementQuery() string {
	return regexp.QuoteMeta(`
        SELECT
            id, booking_id, amount_pence, currency,
            rate_type, payment_method, version,
            client_approved_at, cleaner_approved_at,
            created_at, updated_at
        FROM booking_rate_agreements
        WHERE booking_id = $1
        FOR UPDATE
    `)
}

func approvalUpdateQuery(column string) string {
	return regexp.QuoteMeta(`
            UPDATE booking_rate_agreements
            SET ` + column + ` = NOW(),
                updated_at = NOW()
            WHERE booking_id = $1
            RETURNING ` + column + `, updated_at
        `)
}

func expectApprovalBooking(
	mock sqlmock.Sqlmock,
	status string,
	clientID, cleanerID uint,
) {
	mock.ExpectBegin()
	mock.ExpectQuery(approvalBookingQuery()).
		WithArgs(uint(10)).
		WillReturnRows(sqlmock.NewRows(
			[]string{"status", "client_id", "cleaner_id"},
		).AddRow(status, clientID, cleanerID))
}

func expectApprovalAgreement(
	mock sqlmock.Sqlmock,
	version int,
	clientApproved, cleanerApproved interface{},
) {
	now := time.Now()

	mock.ExpectQuery(approvalAgreementQuery()).
		WithArgs(uint(10)).
		WillReturnRows(sqlmock.NewRows([]string{
			"id", "booking_id", "amount_pence", "currency",
			"rate_type", "payment_method", "version",
			"client_approved_at", "cleaner_approved_at",
			"created_at", "updated_at",
		}).AddRow(
			1, 10, 1500, "GBP", "hourly", "bank_transfer",
			version, clientApproved, cleanerApproved, now, now,
		))
}

func TestRateAgreementApproveSQL_ClientApproval(t *testing.T) {
	repo, mock := newRateAgreementSQLMock(t)
	now := time.Now()

	expectApprovalBooking(mock, "pending", 20, 30)
	expectApprovalAgreement(mock, 1, nil, nil)

	mock.ExpectQuery(approvalUpdateQuery("client_approved_at")).
		WithArgs(uint(10)).
		WillReturnRows(sqlmock.NewRows(
			[]string{"client_approved_at", "updated_at"},
		).AddRow(now, now))

	mock.ExpectCommit()

	agreement, err := repo.Approve(context.Background(), 10, 20, 1)
	if err != nil {
		t.Fatal(err)
	}
	if agreement.ClientApprovedAt == nil ||
		agreement.CleanerApprovedAt != nil {
		t.Fatal("expected client approval only")
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatal(err)
	}
}

func TestRateAgreementApproveSQL_CleanerApproval(t *testing.T) {
	repo, mock := newRateAgreementSQLMock(t)
	now := time.Now()

	expectApprovalBooking(mock, "pending", 20, 30)
	expectApprovalAgreement(mock, 1, now, nil)

	mock.ExpectQuery(approvalUpdateQuery("cleaner_approved_at")).
		WithArgs(uint(10)).
		WillReturnRows(sqlmock.NewRows(
			[]string{"cleaner_approved_at", "updated_at"},
		).AddRow(now, now))

	mock.ExpectCommit()

	agreement, err := repo.Approve(context.Background(), 10, 30, 1)
	if err != nil {
		t.Fatal(err)
	}
	if !agreement.IsFullyApproved() {
		t.Fatal("expected both approvals")
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatal(err)
	}
}

func TestRateAgreementApproveSQL_RepeatApproval(t *testing.T) {
	repo, mock := newRateAgreementSQLMock(t)
	approvedAt := time.Now().Add(-time.Hour)

	expectApprovalBooking(mock, "pending", 20, 30)
	expectApprovalAgreement(mock, 2, approvedAt, nil)
	mock.ExpectCommit()

	agreement, err := repo.Approve(context.Background(), 10, 20, 2)
	if err != nil {
		t.Fatal(err)
	}
	if agreement.ClientApprovedAt == nil ||
		!agreement.ClientApprovedAt.Equal(approvedAt) {
		t.Fatal("repeat approval changed the original timestamp")
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatal(err)
	}
}

func TestRateAgreementApproveSQL_StaleVersion(t *testing.T) {
	repo, mock := newRateAgreementSQLMock(t)

	expectApprovalBooking(mock, "pending", 20, 30)
	expectApprovalAgreement(mock, 3, nil, nil)
	mock.ExpectRollback()

	_, err := repo.Approve(context.Background(), 10, 20, 2)
	if !errors.Is(err, ErrRateAgreementConflict) {
		t.Fatalf("expected conflict, got %v", err)
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatal(err)
	}
}

func TestRateAgreementApproveSQL_ConfirmedBooking(t *testing.T) {
	repo, mock := newRateAgreementSQLMock(t)

	expectApprovalBooking(mock, "confirmed", 20, 30)
	mock.ExpectRollback()

	_, err := repo.Approve(context.Background(), 10, 20, 1)
	if !errors.Is(err, ErrRateAgreementConflict) {
		t.Fatalf("expected conflict, got %v", err)
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatal(err)
	}
}

func TestRateAgreementApproveSQL_UnrelatedUser(t *testing.T) {
	repo, mock := newRateAgreementSQLMock(t)

	expectApprovalBooking(mock, "pending", 20, 30)
	mock.ExpectRollback()

	_, err := repo.Approve(context.Background(), 10, 99, 1)
	if !errors.Is(err, ErrRateAgreementConflict) {
		t.Fatalf("expected conflict, got %v", err)
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatal(err)
	}
}

func TestRateAgreementApproveSQL_MissingAgreement(t *testing.T) {
	repo, mock := newRateAgreementSQLMock(t)

	expectApprovalBooking(mock, "pending", 20, 30)

	mock.ExpectQuery(approvalAgreementQuery()).
		WithArgs(uint(10)).
		WillReturnError(sql.ErrNoRows)

	mock.ExpectRollback()

	_, err := repo.Approve(context.Background(), 10, 20, 1)
	if !errors.Is(err, ErrRateAgreementNotFound) {
		t.Fatalf("expected not found, got %v", err)
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatal(err)
	}
}

func TestRateAgreementApproveSQL_UpdateFailure(t *testing.T) {
	repo, mock := newRateAgreementSQLMock(t)
	expected := errors.New("database update failed")

	expectApprovalBooking(mock, "pending", 20, 30)
	expectApprovalAgreement(mock, 1, nil, nil)

	mock.ExpectQuery(approvalUpdateQuery("client_approved_at")).
		WithArgs(uint(10)).
		WillReturnError(expected)

	mock.ExpectRollback()

	_, err := repo.Approve(context.Background(), 10, 20, 1)
	if !errors.Is(err, expected) {
		t.Fatalf("expected update failure, got %v", err)
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatal(err)
	}
}

func TestRateAgreementApproveSQL_CommitFailure(t *testing.T) {
	repo, mock := newRateAgreementSQLMock(t)
	now := time.Now()
	expected := errors.New("commit failed")

	expectApprovalBooking(mock, "pending", 20, 30)
	expectApprovalAgreement(mock, 1, nil, nil)

	mock.ExpectQuery(approvalUpdateQuery("client_approved_at")).
		WithArgs(uint(10)).
		WillReturnRows(sqlmock.NewRows(
			[]string{"client_approved_at", "updated_at"},
		).AddRow(now, now))

	mock.ExpectCommit().WillReturnError(expected)

	_, err := repo.Approve(context.Background(), 10, 20, 1)
	if !errors.Is(err, expected) {
		t.Fatalf("expected commit failure, got %v", err)
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatal(err)
	}
}

func TestRateAgreementApproveSQL_InvalidInput(t *testing.T) {
	repo, mock := newRateAgreementSQLMock(t)

	for _, tc := range []struct {
		bookingID uint
		userID    uint
		version   int
	}{
		{0, 20, 1},
		{10, 0, 1},
		{10, 20, 0},
		{10, 20, -1},
	} {
		_, err := repo.Approve(
			context.Background(),
			tc.bookingID,
			tc.userID,
			tc.version,
		)
		if !errors.Is(err, ErrInvalidRateAgreement) {
			t.Fatalf("expected invalid input, got %v", err)
		}
	}

	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatal(err)
	}
}
