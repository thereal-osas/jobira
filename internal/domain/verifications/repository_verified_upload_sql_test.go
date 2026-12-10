package verifications

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/DATA-DOG/go-sqlmock"
)

func TestCreateWithVerifiedUploadSuccess(t *testing.T) {
	db, mock, err := sqlmock.New()
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()

	repo := NewSQLRepository(db)

	request := &VerificationRequest{
		UserID:           42,
		VerificationType: VerificationTypeDBS,
		Status:           StatusPending,
	}

	upload := VerifiedUploadReference{
		UploadID:  15,
		OwnerType: "users",
		OwnerID:   42,
		ObjectKey: "kyc/users/42/0123456789abcdef0123456789abcdef.pdf",
		VersionID: "s3-version-123",
	}

	now := time.Now()

	mock.ExpectBegin()

	mock.ExpectExec("UPDATE public.kyc_uploads").
		WithArgs(
			upload.UploadID,
			upload.OwnerType,
			upload.OwnerID,
			uint(42),
			upload.ObjectKey,
			upload.VersionID,
		).
		WillReturnResult(sqlmock.NewResult(0, 1))

	mock.ExpectQuery("INSERT INTO public.verification_requests").
		WithArgs(
			uint(42),
			nil,
			uint(42),
			VerificationTypeDBS,
			"",
			StatusPending,
			uint(15),
			sqlmock.AnyArg(),
		).
		WillReturnRows(
			sqlmock.NewRows([]string{"id", "created_at", "updated_at"}).
				AddRow(100, now, now),
		)

	mock.ExpectCommit()

	err = repo.CreateWithVerifiedUpload(
		context.Background(),
		request,
		upload,
	)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	if request.ID != 100 {
		t.Fatalf("expected verification ID 100, got %d", request.ID)
	}

	if request.DocumentURL != "" {
		t.Fatal("private document URL must remain empty")
	}

	if request.SubmittedBy == nil || *request.SubmittedBy != 42 {
		t.Fatal("incorrect submitter")
	}

	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatal(err)
	}
}

func TestCreateWithVerifiedUploadRollback(t *testing.T) {
	db, mock, err := sqlmock.New()
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()

	repo := NewSQLRepository(db)

	request := &VerificationRequest{
		UserID:           42,
		VerificationType: VerificationTypeDBS,
		Status:           StatusPending,
	}

	upload := VerifiedUploadReference{
		UploadID:  15,
		OwnerType: "users",
		OwnerID:   42,
		ObjectKey: "kyc/users/42/0123456789abcdef0123456789abcdef.pdf",
		VersionID: "s3-version-123",
	}

	mock.ExpectBegin()

	mock.ExpectExec("UPDATE public.kyc_uploads").
		WithArgs(
			upload.UploadID,
			upload.OwnerType,
			upload.OwnerID,
			uint(42),
			upload.ObjectKey,
			upload.VersionID,
		).
		WillReturnResult(sqlmock.NewResult(0, 1))

	mock.ExpectQuery("INSERT INTO public.verification_requests").
		WillReturnError(errors.New("simulated database insert failure"))

	mock.ExpectRollback()

	err = repo.CreateWithVerifiedUpload(
		context.Background(),
		request,
		upload,
	)

	if err == nil {
		t.Fatal("expected transaction failure")
	}

	if request.ID != 0 {
		t.Fatal("failed transaction must not assign verification ID")
	}

	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatal(err)
	}
}

func TestCreateWithVerifiedUploadAlreadyConsumed(t *testing.T) {
	db, mock, err := sqlmock.New()
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()

	repo := NewSQLRepository(db)

	request := &VerificationRequest{
		UserID:           42,
		VerificationType: VerificationTypeDBS,
		Status:           StatusPending,
	}

	upload := VerifiedUploadReference{
		UploadID:  15,
		OwnerType: "users",
		OwnerID:   42,
		ObjectKey: "kyc/users/42/0123456789abcdef0123456789abcdef.pdf",
		VersionID: "s3-version-123",
	}

	mock.ExpectBegin()

	// Simulates PostgreSQL rejecting an upload that is
	// already consumed because status != 'verified'.
	mock.ExpectExec("UPDATE public.kyc_uploads").
		WithArgs(
			upload.UploadID,
			upload.OwnerType,
			upload.OwnerID,
			uint(42),
			upload.ObjectKey,
			upload.VersionID,
		).
		WillReturnResult(sqlmock.NewResult(0, 0))

	mock.ExpectRollback()

	err = repo.CreateWithVerifiedUpload(
		context.Background(),
		request,
		upload,
	)

	if !errors.Is(err, ErrVerifiedUploadUnavailable) {
		t.Fatalf(
			"expected ErrVerifiedUploadUnavailable, got %v",
			err,
		)
	}

	if request.ID != 0 {
		t.Fatal("rejected upload must not create verification")
	}

	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatal(err)
	}
}
