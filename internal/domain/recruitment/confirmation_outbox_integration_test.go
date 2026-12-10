package recruitment

import (
	"context"
	"database/sql"
	"errors"
	"os"
	"strings"
	"testing"
)

func TestIntegrationConfirmAcceptedHireWithOutbox(t *testing.T) {
	db := openRecruitmentTestDB(t)
	f := newRecruitmentFixture(t, db)
	repo := NewSQLRepository(db)
	ctx := context.Background()

	createApplication := func(t *testing.T, status string) int64 {
		t.Helper()

		var jobID int64
		err := db.QueryRow(`
			INSERT INTO jobs (
				client_id, company_id, title, description,
				location, job_type, listing_type, job_purpose
			)
			VALUES (
				$1, $2, 'Recruitment Confirmation Test',
				'Integration test', 'London', 'domestic', 'job', 'recruitment'
			)
			RETURNING id
		`, f.ownerID, f.companyID).Scan(&jobID)
		if err != nil {
			t.Fatal(err)
		}
		f.jobIDs = append(f.jobIDs, jobID)

		var appID int64
		err = db.QueryRow(`
			INSERT INTO applications (
				job_id, cleaner_id, cover_message, status
			)
			VALUES ($1, $2, 'Integration test', $3)
			RETURNING id
		`, jobID, f.candidateID, status).Scan(&appID)
		if err != nil {
			t.Fatal(err)
		}
		f.appIDs = append(f.appIDs, appID)

		return appID
	}

	t.Run("confirmed hire creates XP outbox atomically", func(t *testing.T) {
		appID := createApplication(t, "accepted")

		outcome, err := repo.ConfirmAcceptedHireWithOutbox(
			ctx,
			uint(appID),
			uint(f.companyID),
			uint(f.ownerID),
			EmploymentType("full_time"),
		)
		if err != nil {
			t.Fatal(err)
		}
		if outcome == nil || outcome.Status != "confirmed" {
			t.Fatalf("unexpected outcome: %+v", outcome)
		}

		f.outcomeIDs = append(f.outcomeIDs, int64(outcome.ID))

		var outboxID int64
		var status string
		err = db.QueryRow(`
			SELECT id, status
			FROM recruitment_xp_outbox
			WHERE hiring_outcome_id = $1
		`, outcome.ID).Scan(&outboxID, &status)
		if err != nil {
			t.Fatal(err)
		}
		f.outboxIDs = append(f.outboxIDs, outboxID)

		if status != "pending" {
			t.Fatalf("unexpected outbox status: %s", status)
		}

		_, err = repo.ConfirmAcceptedHireWithOutbox(
			ctx,
			uint(appID),
			uint(f.companyID),
			uint(f.ownerID),
			EmploymentType("full_time"),
		)
		if !errors.Is(err, ErrHireNotConfirmable) {
			t.Fatalf("expected duplicate confirmation rejection, got %v", err)
		}

		var count int
		err = db.QueryRow(`
			SELECT COUNT(*)
			FROM recruitment_xp_outbox
			WHERE hiring_outcome_id = $1
		`, outcome.ID).Scan(&count)
		if err != nil || count != 1 {
			t.Fatalf("expected one outbox event, got %d, err=%v", count, err)
		}
	})

	t.Run("unaccepted application is rejected", func(t *testing.T) {
		appID := createApplication(t, "pending")

		_, err := repo.ConfirmAcceptedHireWithOutbox(
			ctx,
			uint(appID),
			uint(f.companyID),
			uint(f.ownerID),
			EmploymentType("part_time"),
		)
		if !errors.Is(err, ErrHireNotConfirmable) {
			t.Fatalf("expected rejection, got %v", err)
		}

		assertNoHiringOutcome(t, db, appID)
	})

	t.Run("unauthorised user is rejected", func(t *testing.T) {
		appID := createApplication(t, "accepted")

		_, err := repo.ConfirmAcceptedHireWithOutbox(
			ctx,
			uint(appID),
			uint(f.companyID),
			uint(f.candidateID),
			EmploymentType("ongoing"),
		)
		if !errors.Is(err, ErrHireNotConfirmable) {
			t.Fatalf("expected unauthorised rejection, got %v", err)
		}

		assertNoHiringOutcome(t, db, appID)
	})

	t.Run("invalid employment type is rejected", func(t *testing.T) {
		appID := createApplication(t, "accepted")

		_, err := repo.ConfirmAcceptedHireWithOutbox(
			ctx,
			uint(appID),
			uint(f.companyID),
			uint(f.ownerID),
			EmploymentType("temporary"),
		)
		if !errors.Is(err, ErrInvalidOutcome) {
			t.Fatalf("expected invalid outcome, got %v", err)
		}

		assertNoHiringOutcome(t, db, appID)
	})

	t.Run("outbox insert failure rolls back confirmed hire", func(t *testing.T) {
		appID := createApplication(t, "accepted")

		dsn := os.Getenv("TEST_DATABASE_URL")
		isolatedDB, err := sql.Open("postgres", dsn)
		if err != nil {
			t.Fatal(err)
		}
		defer isolatedDB.Close()

		isolatedDB.SetMaxOpenConns(1)
		isolatedDB.SetMaxIdleConns(1)
		isolatedDB.SetConnMaxLifetime(0)

		_, err = isolatedDB.ExecContext(ctx, `
        CREATE TEMP TABLE recruitment_xp_outbox (
            hiring_outcome_id BIGINT NOT NULL,
            hiring_company_id BIGINT NOT NULL,
            candidate_id BIGINT NOT NULL,
            status TEXT NOT NULL CHECK (status <> 'pending')
        ) ON COMMIT PRESERVE ROWS
    `)
		if err != nil {
			t.Fatal(err)
		}

		isolatedRepo := NewSQLRepository(isolatedDB)

		_, err = isolatedRepo.ConfirmAcceptedHireWithOutbox(
			ctx,
			uint(appID),
			uint(f.companyID),
			uint(f.ownerID),
			EmploymentType("full_time"),
		)
		if err == nil {
			t.Fatal("expected XP outbox insertion failure")
		}

		if !strings.Contains(err.Error(), "queue recruitment XP reconciliation") {
			t.Fatalf("expected XP outbox insertion failure, got %v", err)
		}

		assertNoHiringOutcome(t, db, appID)

		var count int
		err = db.QueryRow(`
        SELECT COUNT(*)
        FROM recruitment_xp_outbox
        WHERE hiring_outcome_id IN (
            SELECT id
            FROM recruitment_hiring_outcomes
            WHERE application_id = $1
        )
    `, appID).Scan(&count)
		if err != nil {
			t.Fatal(err)
		}
		if count != 0 {
			t.Fatalf("expected zero committed XP events, got %d", count)
		}
	})
}

func assertNoHiringOutcome(t *testing.T, db *sql.DB, appID int64) {
	t.Helper()

	var count int
	err := db.QueryRow(`
		SELECT COUNT(*)
		FROM recruitment_hiring_outcomes
		WHERE application_id = $1
	`, appID).Scan(&count)
	if err != nil {
		t.Fatal(err)
	}
	if count != 0 {
		t.Fatalf("expected no hiring outcome, found %d", count)
	}
}
