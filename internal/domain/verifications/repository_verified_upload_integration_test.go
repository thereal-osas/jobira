package verifications

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	_ "github.com/lib/pq"
	"os"
	"testing"
	"time"
)

func TestIntegration_CreateWithVerifiedUpload(t *testing.T) {
	dsn := os.Getenv("JOBIRA_TEST_DATABASE_URL")
	if dsn == "" {
		t.Skip("JOBIRA_TEST_DATABASE_URL not configured")
	}

	db, err := sql.Open("postgres", dsn)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { db.Close() })

	ctx := context.Background()

	var databaseName string
	if err := db.QueryRowContext(ctx,
		"SELECT current_database()",
	).Scan(&databaseName); err != nil {
		t.Fatal(err)
	}

	if databaseName != "jobira_test" && databaseName != "jobira_talent_test_20261212182541" {
		t.Fatalf("refusing to modify database %q", databaseName)
	}

	email := fmt.Sprintf("kyc-test-%d@example.invalid", time.Now().UnixNano())

	var userID uint
	err = db.QueryRowContext(ctx, `
        INSERT INTO public.users (full_name, email, password_hash, role)
        VALUES ($1, $2, $3, $4)
        RETURNING id
    `, "KYC Integration Test", email, "test-not-a-real-password", "cleaner").Scan(&userID)
	if err != nil {
		t.Fatal(err)
	}

	var uploadID uint

	t.Cleanup(func() {
		cleanupCtx := context.Background()

		if uploadID != 0 {
			_, err := db.ExecContext(cleanupCtx,
				"DELETE FROM public.verification_requests WHERE kyc_upload_id = $1",
				uploadID,
			)
			if err != nil {
				t.Errorf("verification cleanup: %v", err)
			}

			_, err = db.ExecContext(cleanupCtx,
				"DELETE FROM public.kyc_uploads WHERE id = $1",
				uploadID,
			)
			if err != nil {
				t.Errorf("upload cleanup: %v", err)
			}
		}

		_, err := db.ExecContext(cleanupCtx,
			"DELETE FROM public.users WHERE id = $1",
			userID,
		)
		if err != nil {
			t.Errorf("user cleanup: %v", err)
		}
	})

	objectKey := "kyc/users/" + fmt.Sprint(userID) +
		"/0123456789abcdef0123456789abcdef.pdf"

	versionID := "integration-test-version-1"

	err = db.QueryRowContext(ctx, `
        INSERT INTO public.kyc_uploads (
            owner_type, owner_id, user_id, requested_by,
            object_key, content_type, size_bytes,
            version_id, status, expires_at
        )
        VALUES ('users', $1, $1, $1, $2,
                'application/pdf', 1024, $3,
                'verified', NOW() + INTERVAL '1 hour')
        RETURNING id
    `, userID, objectKey, versionID).Scan(&uploadID)
	if err != nil {
		t.Fatal(err)
	}

	repo := NewSQLRepository(db)

	request := &VerificationRequest{
		UserID:           userID,
		VerificationType: VerificationTypeDBS,
		Status:           StatusPending,
	}

	upload := VerifiedUploadReference{
		UploadID:  uploadID,
		OwnerType: "users",
		OwnerID:   userID,
		ObjectKey: objectKey,
		VersionID: versionID,
	}

	if err := repo.CreateWithVerifiedUpload(ctx, request, upload); err != nil {
		t.Fatal(err)
	}

	var status string
	err = db.QueryRowContext(ctx,
		"SELECT status FROM public.kyc_uploads WHERE id = $1",
		uploadID,
	).Scan(&status)
	if err != nil {
		t.Fatal(err)
	}

	if status != "consumed" {
		t.Fatalf("expected consumed upload, got %q", status)
	}

	var linkedUploadID uint
	err = db.QueryRowContext(ctx, `
        SELECT kyc_upload_id
        FROM public.verification_requests
        WHERE id = $1
    `, request.ID).Scan(&linkedUploadID)
	if err != nil {
		t.Fatal(err)
	}

	if linkedUploadID != uploadID {
		t.Fatalf("expected upload %d, got %d", uploadID, linkedUploadID)
	}

	if request.DocumentURL != "" {
		t.Fatal("private KYC document URL must remain empty")
	}

	// Rollback scenario: failed verification insert.
	// Create another verified upload for the same user.
	rollbackKey := "kyc/users/" + fmt.Sprint(userID) +
		"/abcdef0123456789abcdef0123456789.pdf"

	var rollbackUploadID uint

	err = db.QueryRowContext(ctx, `
        INSERT INTO public.kyc_uploads (
            owner_type, owner_id, user_id, requested_by,
            object_key, content_type, size_bytes,
            version_id, status, expires_at
        )
        VALUES ('users', $1, $1, $1, $2,
                'application/pdf', 1024, $3,
                'verified', NOW() + INTERVAL '1 hour')
        RETURNING id
    `, userID, rollbackKey, versionID).Scan(&rollbackUploadID)
	if err != nil {
		t.Fatal(err)
	}

	t.Cleanup(func() {
		cleanupCtx := context.Background()

		_, cleanupErr := db.ExecContext(
			cleanupCtx,
			"DELETE FROM public.verification_requests WHERE kyc_upload_id = $1",
			rollbackUploadID,
		)
		if cleanupErr != nil {
			t.Errorf("rollback verification cleanup: %v", cleanupErr)
		}

		_, cleanupErr = db.ExecContext(
			cleanupCtx,
			"DELETE FROM public.kyc_uploads WHERE id = $1",
			rollbackUploadID,
		)
		if cleanupErr != nil {
			t.Errorf("rollback upload cleanup: %v", cleanupErr)
		}
	})
	// Create an existing verification linked to the upload.
	// The unique index must reject a second verification using it.
	_, err = db.ExecContext(ctx, `
INSERT INTO public.verification_requests (
user_id, submitted_by, verification_type,
document_url, status, kyc_upload_id,
created_at, updated_at
)
VALUES ($1, $1, $2, '', $3, $4, NOW(), NOW())
`, userID, VerificationTypeDBS, StatusPending, rollbackUploadID)
	if err != nil {
		t.Fatal(err)
	}

	invalidRequest := &VerificationRequest{
		UserID:           userID,
		VerificationType: VerificationTypeDBS,
		Status:           StatusPending,
	}
	rollbackUpload := VerifiedUploadReference{
		UploadID:  rollbackUploadID,
		OwnerType: "users",
		OwnerID:   userID,
		ObjectKey: rollbackKey,
		VersionID: versionID,
	}

	err = repo.CreateWithVerifiedUpload(
		ctx,
		invalidRequest,
		rollbackUpload,
	)

	if err == nil {
		t.Fatal("expected verification insert to fail")
	}

	var rollbackStatus string

	err = db.QueryRowContext(ctx, `
        SELECT status
        FROM public.kyc_uploads
        WHERE id = $1
    `, rollbackUploadID).Scan(&rollbackStatus)
	if err != nil {
		t.Fatal(err)
	}

	if rollbackStatus != "verified" {
		t.Fatalf(
			"expected upload to remain verified after rollback, got %q",
			rollbackStatus,
		)
	}

	// Document reuse scenario: a consumed upload cannot be submitted twice.
	duplicateRequest := &VerificationRequest{
		UserID:           userID,
		VerificationType: VerificationTypeDBS,
		Status:           StatusPending,
	}

	reuseErr := repo.CreateWithVerifiedUpload(
		ctx,
		duplicateRequest,
		upload,
	)

	if !errors.Is(reuseErr, ErrVerifiedUploadUnavailable) {
		t.Fatalf(
			"expected ErrVerifiedUploadUnavailable, got %v",
			reuseErr,
		)
	}

	if duplicateRequest.ID != 0 {
		t.Fatal("reused upload must not create another verification")
	}

	var linkedCount int

	err = db.QueryRowContext(ctx, `
        SELECT COUNT(*)
        FROM public.verification_requests
        WHERE kyc_upload_id = $1
    `, uploadID).Scan(&linkedCount)

	if err != nil {
		t.Fatal(err)
	}

	if linkedCount != 1 {
		t.Fatalf(
			"expected exactly one linked verification, got %d",
			linkedCount,
		)
	}
}
