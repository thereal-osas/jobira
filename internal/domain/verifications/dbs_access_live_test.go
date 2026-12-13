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

func TestDBSAccessLiveAcceptance(t *testing.T) {
	dsn := os.Getenv("JOBIRA_DBS_TEST_DATABASE_URL")
	if dsn == "" {
		t.Skip("DBS test database not configured")
	}

	db, err := sql.Open("postgres", dsn)
	if err != nil {
		t.Fatal(err)
	}

	t.Cleanup(func() { db.Close() })

	ctx := context.Background()

	var database string
	var version int
	var dirty bool

	if err := db.QueryRowContext(ctx,
		"SELECT current_database()",
	).Scan(&database); err != nil {
		t.Fatal(err)
	}

	if database != "jobira_test" && database != "jobira_talent_test_20261212182541" {
		t.Fatal("wrong database")
	}

	if err := db.QueryRowContext(ctx,
		"SELECT version, dirty FROM schema_migrations",
	).Scan(&version, &dirty); err != nil {
		t.Fatal(err)
	}

	if dirty || !((database == "jobira_test" && version == 68) || (database == "jobira_talent_test_20261212182541" && version == 77)) {
		t.Fatal("unexpected database and migration combination")
	}

	stamp := time.Now().UnixNano()

	exec := func(query string, args ...any) {
		t.Helper()
		if _, err := db.ExecContext(ctx, query, args...); err != nil {
			t.Fatal(err)
		}
	}

	insert := func(query string, args ...any) uint {
		t.Helper()
		var id uint

		if err := db.QueryRowContext(
			ctx, query, args...,
		).Scan(&id); err != nil {
			t.Fatal(err)
		}

		return id
	}

	cleanup := func(query string, args ...any) {
		t.Cleanup(func() {
			if _, err := db.ExecContext(
				context.Background(), query, args...,
			); err != nil {
				t.Errorf("fixture cleanup failed: %v", err)
			}
		})
	}

	createUser := func(role, family, label string) uint {
		email := fmt.Sprintf(
			"dbs217.%s.%d@example.invalid", label, stamp,
		)

		id := insert(`
            INSERT INTO users (
                full_name, email, password_hash,
                role, account_family, account_status
            )
            VALUES ($1,$2,'disabled-test-login',$3,$4,'active')
            RETURNING id
        `, "DBS Test "+label, email, role, family)

		cleanup(
			"DELETE FROM users WHERE id=$1 AND email=$2",
			id, email,
		)

		return id
	}

	client := createUser("client", "household", "client")
	outsider := createUser("client", "household", "outsider")
	cleaner := createUser("cleaner", "solo", "cleaner")
	otherCleaner := createUser("cleaner", "solo", "other")

	jobID := insert(`
        INSERT INTO jobs (
            client_id, title, description, location,
            budget, status, job_purpose, job_type, listing_type
        )
        VALUES (
            $1,'217C DBS Acceptance','Synthetic test job',
            'London',1500,'open','personal_cleaning','domestic','shift'
        )
        RETURNING id
    `, client)

	cleanup("DELETE FROM jobs WHERE id=$1", jobID)

	applicationID := insert(`
        INSERT INTO applications (
            job_id, cleaner_id, cover_message, status
        )
        VALUES ($1,$2,'Synthetic DBS application','pending')
        RETURNING id
    `, jobID, cleaner)

	cleanup(
		"DELETE FROM applications WHERE id=$1",
		applicationID,
	)

	objectKey := fmt.Sprintf(
		"kyc/users/%d/%032x.pdf", cleaner, stamp,
	)

	uploadID := insert(`
        INSERT INTO kyc_uploads (
            owner_type, owner_id, user_id,
            requested_by, object_key, content_type,
            size_bytes, version_id, status, expires_at
        )
        VALUES (
            'users',$1,$1,$1,$2,'application/pdf',
            1024,'synthetic-test-version','consumed',
            NOW() + INTERVAL '1 hour'
        )
        RETURNING id
    `, cleaner, objectKey)

	cleanup("DELETE FROM kyc_uploads WHERE id=$1", uploadID)

	verificationID := insert(`
        INSERT INTO verification_requests (
            user_id, submitted_by, verification_type,
            document_url, status, kyc_upload_id
        )
        VALUES ($1,$1,'dbs_check',$2,'pending',$3)
        RETURNING id
    `, cleaner, objectKey, uploadID)

	cleanup(
		"DELETE FROM verification_requests WHERE id=$1",
		verificationID,
	)

	// Synthetic approval fixture only. This does not exercise
	// or replace the existing administrator review workflow.
	approve := func() {
		exec(`
            UPDATE verification_requests
            SET status='approved',
                reviewed_by=$2,
                reviewed_at=NOW() AT TIME ZONE 'UTC',
                expires_at=NULL
            WHERE id=$1
        `, verificationID, client)
	}

	repo := NewSQLRepository(db)

	check := func(
		t *testing.T,
		viewer, provider uint,
		expected bool,
	) {
		t.Helper()

		result, err := repo.GetJobDBSSummary(
			ctx, viewer, jobID, provider,
		)

		if err != nil || result == nil ||
			result.Verified != expected {
			t.Fatalf("summary=%+v error=%v", result, err)
		}
	}

	denied := func(t *testing.T, viewer, provider uint) {
		t.Helper()

		result, err := repo.GetJobDBSSummary(
			ctx, viewer, jobID, provider,
		)

		if !errors.Is(err, ErrForbidden) || result != nil {
			t.Fatalf("access not denied: %+v %v", result, err)
		}
	}

	t.Run("01_pending_certificate_not_verified", func(t *testing.T) {
		check(t, client, cleaner, false)
	})

	t.Run("02_approved_certificate_visible", func(t *testing.T) {
		approve()
		check(t, client, cleaner, true)
	})

	t.Run("03_unrelated_client_denied", func(t *testing.T) {
		denied(t, outsider, cleaner)
	})

	t.Run("04_non_applicant_denied", func(t *testing.T) {
		denied(t, client, otherCleaner)
	})

	t.Run("05_expired_certificate_not_verified", func(t *testing.T) {
		exec(`
            UPDATE verification_requests
            SET expires_at=(NOW() AT TIME ZONE 'UTC')
                - INTERVAL '1 day'
            WHERE id=$1
        `, verificationID)

		check(t, client, cleaner, false)
		approve()
	})

	t.Run("06_rejected_certificate_not_verified", func(t *testing.T) {
		exec(`
            UPDATE verification_requests
            SET status='rejected'
            WHERE id=$1
        `, verificationID)

		check(t, client, cleaner, false)
		approve()
	})

	t.Run("07_unlinked_evidence_not_verified", func(t *testing.T) {
		exec(`
            UPDATE verification_requests
            SET kyc_upload_id=NULL
            WHERE id=$1
        `, verificationID)

		check(t, client, cleaner, false)

		exec(`
            UPDATE verification_requests
            SET kyc_upload_id=$2
            WHERE id=$1
        `, verificationID, uploadID)
	})

	t.Run("08_rejected_application_denied", func(t *testing.T) {
		exec(`
            UPDATE applications SET status='rejected'
            WHERE id=$1
        `, applicationID)

		denied(t, client, cleaner)

		exec(`
            UPDATE applications SET status='pending'
            WHERE id=$1
        `, applicationID)
	})

	t.Run("09_closed_job_denied", func(t *testing.T) {
		exec("UPDATE jobs SET status='closed' WHERE id=$1", jobID)

		denied(t, client, cleaner)

		exec("UPDATE jobs SET status='open' WHERE id=$1", jobID)
	})

	t.Run("10_cleaner_cannot_access_client_endpoint", func(t *testing.T) {
		denied(t, cleaner, cleaner)
	})
}
