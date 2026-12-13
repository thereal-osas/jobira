package verifications

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"os"
	"sync"
	"testing"
	"time"

	_ "github.com/lib/pq"
)

func TestIntegration_ConcurrentVerifiedUpload(t *testing.T) {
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

	email := fmt.Sprintf(
		"kyc-concurrent-%d@example.invalid",
		time.Now().UnixNano(),
	)

	var userID uint

	err = db.QueryRowContext(ctx, `
INSERT INTO public.users (
full_name, email, password_hash, role
)
VALUES ($1, $2, $3, $4)
RETURNING id
`, "KYC Concurrency Test", email,
		"test-not-a-real-password", "cleaner",
	).Scan(&userID)

	if err != nil {
		t.Fatal(err)
	}

	var uploadID uint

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

		if _, err := db.ExecContext(cleanupCtx,
			"DELETE FROM public.users WHERE id = $1",
			userID,
		); err != nil {
			t.Errorf("user cleanup: %v", err)
		}
	})

	objectKey := fmt.Sprintf(
		"kyc/users/%d/1234567890abcdef1234567890abcdef.pdf",
		userID,
	)

	versionID := "concurrency-test-version-1"

	err = db.QueryRowContext(ctx, `
INSERT INTO public.kyc_uploads (
owner_type, owner_id, user_id, requested_by,
object_key, content_type, size_bytes,
version_id, status, expires_at
)
VALUES (
'users', $1, $1, $1,
$2, 'application/pdf', 1024,
$3, 'verified', NOW() + INTERVAL '1 hour'
)
RETURNING id
`, userID, objectKey, versionID).Scan(&uploadID)

	if err != nil {
		t.Fatal(err)
	}

	repo := NewSQLRepository(db)

	upload := VerifiedUploadReference{
		UploadID:  uploadID,
		OwnerType: "users",
		OwnerID:   userID,
		ObjectKey: objectKey,
		VersionID: versionID,
	}

	// Release both workers simultaneously.
	start := make(chan struct{})
	results := make(chan error, 2)

	var wg sync.WaitGroup
	wg.Add(2)

	for i := 0; i < 2; i++ {
		go func() {
			defer wg.Done()

			request := &VerificationRequest{
				UserID:           userID,
				VerificationType: VerificationTypeDBS,
				Status:           StatusPending,
			}

			<-start

			results <- repo.CreateWithVerifiedUpload(
				ctx,
				request,
				upload,
			)
		}()
	}

	close(start)
	wg.Wait()
	close(results)

	successes := 0
	rejected := 0

	for result := range results {
		switch {
		case result == nil:
			successes++
		case errors.Is(result, ErrVerifiedUploadUnavailable):
			rejected++
		default:
			t.Fatalf("unexpected submission error: %v", result)
		}
	}

	if successes != 1 || rejected != 1 {
		t.Fatalf(
			"expected one success and one rejection, got successes=%d rejected=%d",
			successes, rejected,
		)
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
