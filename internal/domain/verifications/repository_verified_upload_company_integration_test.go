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

func TestIntegration_CompanyVerifiedUpload(t *testing.T) {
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

	tests := []struct {
		name      string
		wrongUser bool
	}{
		{name: "AuthorizedCompanyUpload"},
		{name: "WrongCompanyRepresentative", wrongUser: true},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			email := fmt.Sprintf(
				"kyc-company-%s-%d@example.invalid",
				tt.name,
				time.Now().UnixNano(),
			)

			var ownerID, otherID, companyID, uploadID uint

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

				if companyID != 0 {
					if _, err := db.ExecContext(cleanupCtx,
						"DELETE FROM public.companies WHERE id = $1",
						companyID,
					); err != nil {
						t.Errorf("company cleanup: %v", err)
					}
				}

				for _, id := range []uint{otherID, ownerID} {
					if id == 0 {
						continue
					}
					if _, err := db.ExecContext(cleanupCtx,
						"DELETE FROM public.users WHERE id = $1",
						id,
					); err != nil {
						t.Errorf("user cleanup %d: %v", id, err)
					}
				}
			})

			err := db.QueryRowContext(ctx, `
INSERT INTO public.users (
full_name, email, password_hash, role
)
VALUES ($1, $2, $3, 'cleaner')
RETURNING id
`, "KYC Company Owner", email,
				"test-not-a-real-password",
			).Scan(&ownerID)
			if err != nil {
				t.Fatal(err)
			}

			err = db.QueryRowContext(ctx, `
INSERT INTO public.companies (owner_id, name)
VALUES ($1, $2)
RETURNING id
`, ownerID, "KYC Integration Test Company",
			).Scan(&companyID)
			if err != nil {
				t.Fatal(err)
			}

			submittedBy := ownerID

			if tt.wrongUser {
				otherEmail := fmt.Sprintf(
					"kyc-company-other-%d@example.invalid",
					time.Now().UnixNano(),
				)

				err = db.QueryRowContext(ctx, `
INSERT INTO public.users (
full_name, email, password_hash, role
)
VALUES ($1, $2, $3, 'cleaner')
RETURNING id
`, "KYC Other Representative", otherEmail,
					"test-not-a-real-password",
				).Scan(&otherID)
				if err != nil {
					t.Fatal(err)
				}

				submittedBy = otherID
			}

			objectKey := fmt.Sprintf(
				"kyc/companies/%d/abcdef0123456789abcdef0123456789.pdf",
				companyID,
			)
			versionID := "company-test-version-1"

			err = db.QueryRowContext(ctx, `
INSERT INTO public.kyc_uploads (
owner_type, owner_id, company_id, requested_by,
object_key, content_type, size_bytes,
version_id, status, expires_at
)
VALUES (
'companies', $1, $1, $2,
$3, 'application/pdf', 1024,
$4, 'verified', NOW() + INTERVAL '1 hour'
)
RETURNING id
`, companyID, ownerID, objectKey, versionID,
			).Scan(&uploadID)
			if err != nil {
				t.Fatal(err)
			}

			request := &VerificationRequest{
				CompanyID:        &companyID,
				SubmittedBy:      &submittedBy,
				VerificationType: VerificationTypeInsurance,
				Status:           StatusPending,
			}

			upload := VerifiedUploadReference{
				UploadID:  uploadID,
				OwnerType: "companies",
				OwnerID:   companyID,
				ObjectKey: objectKey,
				VersionID: versionID,
			}

			repo := NewSQLRepository(db)
			err = repo.CreateWithVerifiedUpload(ctx, request, upload)

			if tt.wrongUser {
				if !errors.Is(err, ErrVerifiedUploadUnavailable) {
					t.Fatalf(
						"expected ErrVerifiedUploadUnavailable, got %v",
						err,
					)
				}
			} else if err != nil {
				t.Fatalf("expected successful submission, got %v", err)
			}

			expectedStatus := "consumed"
			expectedCount := 1
			if tt.wrongUser {
				expectedStatus = "verified"
				expectedCount = 0
			}

			var status string
			if err := db.QueryRowContext(ctx,
				"SELECT status FROM public.kyc_uploads WHERE id = $1",
				uploadID,
			).Scan(&status); err != nil {
				t.Fatal(err)
			}

			if status != expectedStatus {
				t.Fatalf(
					"expected upload status %q, got %q",
					expectedStatus, status,
				)
			}

			var count int
			if err := db.QueryRowContext(ctx, `
SELECT COUNT(*)
FROM public.verification_requests
WHERE kyc_upload_id = $1
`, uploadID).Scan(&count); err != nil {
				t.Fatal(err)
			}

			if count != expectedCount {
				t.Fatalf(
					"expected %d verification requests, got %d",
					expectedCount, count,
				)
			}

			if !tt.wrongUser && request.DocumentURL != "" {
				t.Fatal("company private document URL must remain empty")
			}
		})
	}
}
