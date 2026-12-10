package profiles

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"net/url"
	"os"
	"testing"
	"time"

	_ "github.com/lib/pq"
)

func TestPassportEvidenceLive(t *testing.T) {
	dsn := os.Getenv("JOBIRA_PASSPORT_EVIDENCE_TEST_DATABASE_URL")

	if dsn == "" {
		t.Skip("Passport evidence acceptance database not configured")
	}

	parsed, err := url.Parse(dsn)

	if err != nil ||
		parsed.Hostname() != "localhost" ||
		parsed.Port() != "5433" ||
		parsed.Path != "/jobira_test" {
		t.Fatal("Unsafe acceptance database")
	}

	db, err := sql.Open("postgres", dsn)
	if err != nil {
		t.Fatal("Database initialization failed")
	}
	defer db.Close()

	ctx, cancel := context.WithTimeout(
		context.Background(), 45*time.Second,
	)
	defer cancel()

	var database string
	var version int
	var dirty bool

	if err := db.QueryRowContext(ctx, `
        SELECT current_database(), version, dirty
        FROM schema_migrations
    `).Scan(&database, &version, &dirty); err != nil {
		t.Fatal(err)
	}

	if database != "jobira_test" || version != 74 || dirty {
		t.Fatal("Unexpected acceptance database state")
	}

	prefix := fmt.Sprintf(
		"passport226-%d", time.Now().UnixNano(),
	)

	var users []uint

	defer func() {
		cleanupCtx, cancel := context.WithTimeout(
			context.Background(), 15*time.Second,
		)
		defer cancel()

		for _, id := range users {
			if _, err := db.ExecContext(cleanupCtx, `
                DELETE FROM passport_professional_references
                WHERE user_id = $1 OR reviewed_by = $1
            `, id); err != nil {
				t.Errorf("Reference cleanup: %v", err)
			}

			if _, err := db.ExecContext(cleanupCtx, `
                DELETE FROM passport_experience_verifications
                WHERE user_id = $1 OR reviewed_by = $1
            `, id); err != nil {
				t.Errorf("Experience cleanup: %v", err)
			}
		}

		for _, id := range users {
			if _, err := db.ExecContext(cleanupCtx,
				`DELETE FROM users WHERE id = $1`, id,
			); err != nil {
				t.Errorf("User cleanup: %v", err)
			}
		}
	}()

	createUser := func(
		suffix, role, family, status string,
	) uint {
		t.Helper()

		var id uint

		err := db.QueryRowContext(ctx, `
            INSERT INTO users (
                full_name, email, password_hash,
                role, account_family, account_status
            )
            VALUES ($1,$2,$3,$4,NULLIF($5,''),$6)
            RETURNING id
        `,
			"Passport acceptance "+suffix,
			prefix+"-"+suffix+"@example.invalid",
			"test-only-not-a-login-password",
			role, family, status,
		).Scan(&id)

		if err != nil {
			t.Fatal(err)
		}

		users = append(users, id)
		return id
	}

	owner := createUser(
		"solo", "cleaner", "solo", "active",
	)

	outsider := createUser(
		"client", "client", "household", "active",
	)

	admin := createUser(
		"admin", "admin", "", "active",
	)

	suspended := createUser(
		"suspended", "cleaner", "solo", "suspended",
	)

	repo := NewPassportRepository(db)

	experience := PassportExperienceRequest{
		ClaimedYears:    13,
		EvidenceSummary: "Thirteen years of professional cleaning",
	}

	reference := func(number int) PassportReferenceRequest {
		return PassportReferenceRequest{
			RefereeName: fmt.Sprintf("Previous Client %d", number),
			RefereeEmail: fmt.Sprintf(
				"reference-%d@example.invalid", number,
			),
			Organisation:     "Previous employer",
			Relationship:     "Professional cleaning client",
			ReferenceSummary: "Confirmed previous cleaning work",
			ConsentConfirmed: true,
		}
	}

	var experienceID uint
	var referenceIDs []uint

	if !t.Run("01_eligible_account_submission", func(t *testing.T) {
		experienceID, err = repo.SubmitExperience(
			ctx, owner, experience,
		)

		if err != nil || experienceID == 0 {
			t.Fatalf("Experience submission failed: %v", err)
		}

		result, err := repo.GetVerifiedHistoricalRewards(
			ctx, owner,
		)

		if err != nil || result.TotalXP != 0 {
			t.Fatal("Pending experience incorrectly earned rewards")
		}
	}) {
		return
	}

	t.Run("02_ineligible_and_suspended_accounts", func(t *testing.T) {
		for _, id := range []uint{outsider, suspended} {
			if _, err := repo.SubmitExperience(
				ctx, id, experience,
			); !errors.Is(err, ErrPassportForbidden) {
				t.Fatalf("Unauthorized submission: %v", err)
			}

			if _, err := repo.SubmitReference(
				ctx, id, reference(1),
			); !errors.Is(err, ErrPassportForbidden) {
				t.Fatalf("Unauthorized reference: %v", err)
			}
		}
	})

	t.Run("03_duplicate_experience_denied", func(t *testing.T) {
		_, err := repo.SubmitExperience(ctx, owner, experience)

		if !errors.Is(err, ErrPassportEvidenceConflict) {
			t.Fatalf("Duplicate experience not rejected: %v", err)
		}
	})

	if !t.Run("04_reference_submission_and_duplicates", func(t *testing.T) {
		for i := 1; i <= 6; i++ {
			id, err := repo.SubmitReference(
				ctx, owner, reference(i),
			)

			if err != nil || id == 0 {
				t.Fatalf("Reference submission failed: %v", err)
			}

			referenceIDs = append(referenceIDs, id)
		}

		_, err := repo.SubmitReference(
			ctx, owner, reference(1),
		)

		if !errors.Is(err, ErrPassportEvidenceConflict) {
			t.Fatalf("Duplicate reference not rejected: %v", err)
		}

		self := reference(7)
		self.RefereeEmail = prefix + "-solo@example.invalid"

		if _, err := repo.SubmitReference(
			ctx, owner, self,
		); !errors.Is(err, ErrPassportInvalid) {
			t.Fatalf("Self-reference not rejected: %v", err)
		}
	}) {
		return
	}

	t.Run("05_non_admin_review_denied", func(t *testing.T) {
		req := PassportEvidenceReview{
			Status:        "verified",
			VerifiedYears: 13,
			Reason:        "Unauthorized review attempt",
		}

		for _, id := range []uint{owner, outsider, suspended} {
			err := repo.ReviewEvidence(
				ctx, id, experienceID, "experience", req,
			)

			if !errors.Is(err, ErrPassportForbidden) {
				t.Fatalf("Unauthorized review result: %v", err)
			}
		}
	})

	if !t.Run("06_admin_experience_verification", func(t *testing.T) {
		err := repo.ReviewEvidence(
			ctx, admin, experienceID, "experience",
			PassportEvidenceReview{
				Status:        "verified",
				VerifiedYears: 13,
				Reason:        "Employment independently confirmed",
			},
		)

		if err != nil {
			t.Fatal(err)
		}

		result, err := repo.GetVerifiedHistoricalRewards(
			ctx, owner,
		)

		if err != nil ||
			result.ExperienceXP != 4 ||
			result.ExperienceBadge != "Senior Professional" ||
			result.TotalXP != 4 {
			t.Fatalf("Incorrect experience reward: %+v %v", result, err)
		}
	}) {
		return
	}

	if !t.Run("07_verified_references_and_reward_cap", func(t *testing.T) {
		for _, id := range referenceIDs {
			err := repo.ReviewEvidence(
				ctx, admin, id, "reference",
				PassportEvidenceReview{
					Status:     "verified",
					IsPositive: true,
					Reason:     "Referee independently contacted",
				},
			)

			if err != nil {
				t.Fatal(err)
			}
		}

		result, err := repo.GetVerifiedHistoricalRewards(
			ctx, owner,
		)

		if err != nil ||
			result.ReferencesXP != 5 ||
			result.TotalXP != 9 ||
			!result.ReferenceVerified ||
			!result.HighlyRecommended {
			t.Fatalf("Incorrect reference rewards: %+v %v", result, err)
		}
	}) {
		return
	}

	t.Run("08_duplicate_review_denied", func(t *testing.T) {
		err := repo.ReviewEvidence(
			ctx, admin, referenceIDs[0], "reference",
			PassportEvidenceReview{
				Status:     "verified",
				IsPositive: true,
				Reason:     "Duplicate review attempt",
			},
		)

		if !errors.Is(err, ErrPassportInvalid) {
			t.Fatalf("Duplicate review not rejected: %v", err)
		}
	})

	t.Run("09_revocation_recalculates_rewards", func(t *testing.T) {
		for _, id := range referenceIDs[:2] {
			err := repo.ReviewEvidence(
				ctx, admin, id, "reference",
				PassportEvidenceReview{
					Status: "revoked",
					Reason: "Reference authenticity invalidated",
				},
			)

			if err != nil {
				t.Fatal(err)
			}
		}

		result, err := repo.GetVerifiedHistoricalRewards(
			ctx, owner,
		)

		if err != nil ||
			result.ReferencesXP != 4 ||
			result.TotalXP != 8 ||
			result.HighlyRecommended {
			t.Fatalf("Incorrect revoked reference rewards: %+v %v", result, err)
		}

		err = repo.ReviewEvidence(
			ctx, admin, experienceID, "experience",
			PassportEvidenceReview{
				Status: "revoked",
				Reason: "Employment evidence invalidated",
			},
		)

		if err != nil {
			t.Fatal(err)
		}

		result, err = repo.GetVerifiedHistoricalRewards(
			ctx, owner,
		)

		if err != nil ||
			result.ExperienceXP != 0 ||
			result.ExperienceBadge != "" ||
			result.TotalXP != 4 {
			t.Fatalf("Incorrect revoked experience rewards: %+v %v", result, err)
		}
	})

	t.Run("10_rejected_evidence_and_family_eligibility", func(t *testing.T) {
		for _, family := range []string{
			"duo", "small_team", "company",
		} {
			role := "cleaner"
			if family == "company" {
				role = "company"
			}

			id := createUser(family, role, family, "active")

			evidenceID, err := repo.SubmitExperience(
				ctx, id, experience,
			)

			if err != nil {
				t.Fatalf("Eligible family %s rejected: %v", family, err)
			}

			err = repo.ReviewEvidence(
				ctx, admin, evidenceID, "experience",
				PassportEvidenceReview{
					Status: "rejected",
					Reason: "Insufficient supporting evidence",
				},
			)

			if err != nil {
				t.Fatal(err)
			}

			result, err := repo.GetVerifiedHistoricalRewards(
				ctx, id,
			)

			if err != nil || result.TotalXP != 0 {
				t.Fatal("Rejected evidence incorrectly earned rewards")
			}
		}
	})
}
