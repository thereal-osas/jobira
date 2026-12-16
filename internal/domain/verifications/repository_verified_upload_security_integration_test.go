package verifications

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"os"
	"testing"
	"time"

	_ "github.com/lib/pq"
)

func TestIntegration_VerifiedUploadSecurity(t *testing.T) {
	dsn := os.Getenv("JOBIRA_TEST_DATABASE_URL")
	if dsn == "" {
		t.Skip("JOBIRA_TEST_DATABASE_URL not configured")
	}

	db, err := sql.Open("postgres", dsn)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = db.Close() })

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

	repo := NewSQLRepository(db)

	t.Run("ExpiredUpload", func(t *testing.T) {
		testVerifiedUploadRejection(t, ctx, db, repo, true, false)
	})

	t.Run("CrossUserAccess", func(t *testing.T) {
		testVerifiedUploadRejection(t, ctx, db, repo, false, true)
	})
}

func testVerifiedUploadRejection(
	t *testing.T,
	ctx context.Context,
	db *sql.DB,
	repo *SQLRepository,
	expired bool,
	crossUser bool,
) {
	t.Helper()

	email := fmt.Sprintf(
		"kyc-security-%d@example.invalid",
		time.Now().UnixNano(),
	)

	var ownerID uint
	err := db.QueryRowContext(ctx, `
INSERT INTO public.users (
full_name, email, password_hash, role
)
VALUES ($1, $2, $3, 'cleaner')
RETURNING id
`, "KYC Security Owner", email, "test-not-a-real-password").Scan(&ownerID)
	if err != nil {
		t.Fatal(err)
	}

	var uploadID uint
	var otherUserID uint

	t.Cleanup(func() {
		cleanupCtx := context.Background()

		if uploadID != 0 {
			if _, err := db.ExecContext(cleanupCtx,
				"DELETE FROM public.verification_requests WHERE kyc_upload_id = $1",
				uploadID,
			); err != nil {
				t.Errorf("verification cleanup: %v", err)
			}

			if _, err := db.ExecContext(cleanupCtx,
				"DELETE FROM public.kyc_uploads WHERE id = $1",
				uploadID,
			); err != nil {
				t.Errorf("upload cleanup: %v", err)
			}
		}

		if otherUserID != 0 {
			if _, err := db.ExecContext(cleanupCtx,
				"DELETE FROM public.users WHERE id = $1",
				otherUserID,
			); err != nil {
				t.Errorf("other user cleanup: %v", err)
			}
		}

		if _, err := db.ExecContext(cleanupCtx,
			"DELETE FROM public.users WHERE id = $1",
			ownerID,
		); err != nil {
			t.Errorf("owner cleanup: %v", err)
		}
	})

	objectKey := fmt.Sprintf(
		"kyc/users/%d/abcdefabcdefabcdefabcdefabcdefab.pdf",
		ownerID,
	)
	versionID := "security-test-version-1"

	expiry := time.Now().Add(time.Hour)
	if expired {
		expiry = time.Now().Add(2 * time.Second)
	}

	err = db.QueryRowContext(ctx, `
INSERT INTO public.kyc_uploads (
owner_type, owner_id, user_id, requested_by,
object_key, content_type, size_bytes,
version_id, status, expires_at
)
VALUES (
'users', $1, $1, $1,
$2, 'application/pdf', 1024,
$3, 'verified', $4
)
RETURNING id
`, ownerID, objectKey, versionID, expiry).Scan(&uploadID)
	if err != nil {
		t.Fatal(err)
	}

	submitterID := ownerID

	if crossUser {
		otherEmail := fmt.Sprintf(
			"kyc-other-%d@example.invalid",
			time.Now().UnixNano(),
		)

		err = db.QueryRowContext(ctx, `
INSERT INTO public.users (
full_name, email, password_hash, role
)
VALUES ($1, $2, $3, 'cleaner')
RETURNING id
`, "KYC Other User", otherEmail,
			"test-not-a-real-password",
		).Scan(&otherUserID)
		if err != nil {
			t.Fatal(err)
		}

		submitterID = otherUserID
	}

	request := &VerificationRequest{
		UserID:           submitterID,
		VerificationType: VerificationTypeDBS,
		Status:           StatusPending,
	}

	upload := VerifiedUploadReference{
		UploadID:  uploadID,
		OwnerType: "users",
		OwnerID:   submitterID,
		ObjectKey: objectKey,
		VersionID: versionID,
	}

	if expired {
		time.Sleep(3 * time.Second)
	}

	err = repo.CreateWithVerifiedUpload(ctx, request, upload)

	if !errors.Is(err, ErrVerifiedUploadUnavailable) {
		t.Fatalf(
			"expected ErrVerifiedUploadUnavailable, got %v",
			err,
		)
	}

	if request.ID != 0 {
		t.Fatalf("rejected request unexpectedly received ID %d", request.ID)
	}

	var status string
	if err := db.QueryRowContext(ctx,
		"SELECT status FROM public.kyc_uploads WHERE id = $1",
		uploadID,
	).Scan(&status); err != nil {
		t.Fatal(err)
	}

	if status != "verified" {
		t.Fatalf("expected upload to remain verified, got %q", status)
	}

	var count int
	if err := db.QueryRowContext(ctx, `
SELECT COUNT(*)
FROM public.verification_requests
WHERE kyc_upload_id = $1
`, uploadID).Scan(&count); err != nil {
		t.Fatal(err)
	}

	if count != 0 {
		t.Fatalf("expected zero verification requests, got %d", count)
	}
}
