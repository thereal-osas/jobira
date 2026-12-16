package profiles

import (
	"context"
	"crypto/sha256"
	"database/sql"
	"errors"
	"fmt"
	"net/url"
	"os"
	"testing"
	"time"

	_ "github.com/lib/pq"
	"github.com/rodrigueghenda/jobira/internal/domain/subscriptionaccess"
	"github.com/rodrigueghenda/jobira/internal/platform/mediaupload"
)

type passportLiveDownloadSigner struct{}

func (passportLiveDownloadSigner) CreatePortfolioDownloadURL(
	ctx context.Context,
	ownerType string,
	ownerID uint,
	key string,
) (string, error) {
	return "https://storage.example.invalid/" + key, nil
}

func TestPassportPortfolioLive(t *testing.T) {
	dsn := os.Getenv("JOBIRA_PASSPORT_PORTFOLIO_TEST_DATABASE_URL")

	if dsn == "" {
		t.Fatal("Portfolio acceptance database not configured")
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
		context.Background(), 90*time.Second,
	)
	defer cancel()

	var database string
	var version int
	var dirty bool

	err = db.QueryRowContext(ctx, `
        SELECT current_database(), version, dirty
        FROM schema_migrations
    `).Scan(&database, &version, &dirty)

	if err != nil ||
		database != "jobira_test" ||
		version < 74 || dirty {
		t.Fatal("Unexpected acceptance database state", err)
	}

	prefix := fmt.Sprintf(
		"passportportfolio226-%d", time.Now().UnixNano(),
	)

	var users []uint

	defer func() {
		cleanupCtx, cancel := context.WithTimeout(
			context.Background(), 30*time.Second,
		)
		defer cancel()

		for _, id := range users {
			for _, query := range []string{
				`DELETE FROM passport_experience_verifications WHERE user_id = $1`,
				`DELETE FROM passport_professional_references WHERE user_id = $1`,
				`DELETE FROM passport_portfolio_projects WHERE user_id = $1`,
				`DELETE FROM profile_media WHERE owner_user_id = $1`,
			} {
				if _, err := db.ExecContext(
					cleanupCtx, query, id,
				); err != nil {
					t.Errorf("Portfolio cleanup: %v", err)
				}
			}
		}

		// Administrator accounts cannot be deleted (migration 81), so the
		// admin fixture stays in the throwaway database.
		for _, id := range users {
			if _, err := db.ExecContext(
				cleanupCtx,
				`DELETE FROM users WHERE id = $1 AND role <> 'admin'`, id,
			); err != nil {
				t.Errorf("User cleanup: %v", err)
			}
		}
	}()

	createUser := func(
		suffix, role, family string,
	) uint {
		t.Helper()

		var id uint

		err := db.QueryRowContext(ctx, `
            INSERT INTO users (
                full_name, email, password_hash,
                role, account_family, account_status
            )
            VALUES ($1,$2,$3,$4,NULLIF($5,''),'active')
            RETURNING id
        `,
			"Portfolio acceptance "+suffix,
			prefix+"-"+suffix+"@example.invalid",
			"test-only-not-a-login-password",
			role, family,
		).Scan(&id)

		if err != nil {
			t.Fatal(err)
		}

		users = append(users, id)
		return id
	}

	owner := createUser("solo", "cleaner", "solo")
	other := createUser("other", "cleaner", "solo")
	client := createUser("client", "client", "household")
	admin := createUser("admin", "admin", "")

	repo := NewPassportRepository(db)
	signer := passportLiveDownloadSigner{}

	professional := PassportPortfolioProjectRequest{
		Title:               "Previous professional cleaning",
		Description:         "Verified previous work fixture",
		EvidenceSummary:     "Previous client confirmation",
		PermissionConfirmed: true,
		Classification:      "professional_work",
	}

	promotional := PassportPortfolioProjectRequest{
		Title:               "Business showcase",
		Description:         "AI promotional fixture",
		PermissionConfirmed: true,
		Classification:      "ai_promotion",
	}

	var projectID, aiProjectID uint
	var photoID, videoID, aiMediaID uint

	metadata := func(
		userID uint,
		number int,
		format string,
	) (*mediaupload.VerifiedPortfolioObject, string) {
		ext := "jpg"
		duration := 0

		if format == "video" {
			ext = "mp4"
			duration = 30
		}

		filename := fmt.Sprintf("%032x.%s", number, ext)

		hash := sha256.Sum256(
			[]byte(fmt.Sprintf("fixture-content-%d", number)),
		)

		return &mediaupload.VerifiedPortfolioObject{
				ObjectKey: fmt.Sprintf(
					"portfolio-pending/users/%d/%s",
					userID, filename,
				),
				VersionID: "acceptance-version",
				Metadata: mediaupload.PortfolioMetadata{
					Format:          format,
					DurationSeconds: duration,
					ContentSHA256:   fmt.Sprintf("%x", hash),
				},
			}, fmt.Sprintf(
				"portfolio-media/users/%d/%s",
				userID, filename,
			)
	}

	register := func(
		userID, project uint,
		number int,
		format, aiUsage string,
	) (uint, error) {
		verified, key := metadata(userID, number, format)

		return repo.RegisterPromotedPortfolioMedia(
			ctx, userID, project, verified, key, aiUsage,
		)
	}

	approveMedia := func(t *testing.T, id uint) {
		t.Helper()

		result, err := db.ExecContext(ctx, `
            UPDATE profile_media
            SET moderation_status = 'approved'
            WHERE id = $1
        `, id)

		if err != nil {
			t.Fatal(err)
		}

		affected, err := result.RowsAffected()

		if err != nil || affected != 1 {
			t.Fatal("Media approval fixture failed")
		}
	}

	countRewards := func(t *testing.T) int {
		t.Helper()

		tx, err := db.BeginTx(ctx, &sql.TxOptions{
			ReadOnly: true,
		})
		if err != nil {
			t.Fatal(err)
		}
		defer tx.Rollback()

		count, err := passportVerifiedPortfolioCount(
			ctx, tx, owner,
		)
		if err != nil {
			t.Fatal(err)
		}

		if err := tx.Commit(); err != nil {
			t.Fatal(err)
		}

		var persistedXP, totalXP int

		err = db.QueryRowContext(ctx, `
            SELECT portfolio_xp, total_xp
            FROM passport_historical_xp
            WHERE user_id = $1
        `, owner).Scan(&persistedXP, &totalXP)

		if err != nil {
			t.Fatal("Persisted historical XP missing", err)
		}

		if persistedXP != count || totalXP != count {
			t.Fatalf(
				"Historical XP mismatch: expected %d, portfolio %d, total %d",
				count, persistedXP, totalXP,
			)
		}

		var beforeEvents int

		err = db.QueryRowContext(ctx, `
            SELECT COUNT(*)
            FROM passport_historical_xp_events
            WHERE user_id = $1
        `, owner).Scan(&beforeEvents)

		if err != nil {
			t.Fatal(err)
		}

		rewards, err := repo.ReconcileHistoricalXP(
			ctx, owner, "Duplicate reconciliation acceptance",
		)

		if err != nil || rewards.TotalXP != count {
			t.Fatal("Repeated reconciliation failed", err)
		}

		var afterEvents, eventDelta int

		err = db.QueryRowContext(ctx, `
            SELECT COUNT(*), COALESCE(SUM(xp_delta), 0)
            FROM passport_historical_xp_events
            WHERE user_id = $1
        `, owner).Scan(&afterEvents, &eventDelta)

		if err != nil {
			t.Fatal(err)
		}

		if beforeEvents != afterEvents {
			t.Fatal("Duplicate historical XP event generated")
		}

		if eventDelta != totalXP {
			t.Fatal("Historical XP audit balance mismatch")
		}

		return count
	}

	run := func(name string, fn func(*testing.T)) {
		t.Helper()

		if !t.Run(name, fn) {
			t.FailNow()
		}
	}

	run("01_project_creation_and_eligibility", func(t *testing.T) {
		projectID, err = repo.CreatePortfolioProject(
			ctx, owner, professional,
		)
		if err != nil || projectID == 0 {
			t.Fatal("Professional project creation failed", err)
		}

		aiProjectID, err = repo.CreatePortfolioProject(
			ctx, owner, promotional,
		)
		if err != nil || aiProjectID == 0 {
			t.Fatal("Promotional project creation failed", err)
		}

		if _, err := repo.CreatePortfolioProject(
			ctx, client, professional,
		); !errors.Is(err, ErrPassportForbidden) {
			t.Fatalf("Client project should be denied: %v", err)
		}
	})

	run("02_atomic_photo_registration", func(t *testing.T) {
		photoID, err = register(
			owner, projectID, 1, "photo", "none",
		)

		if err != nil || photoID == 0 {
			t.Fatal("Photo registration failed", err)
		}

		var count int

		err = db.QueryRowContext(ctx, `
            SELECT COUNT(*)
            FROM passport_portfolio_media ppm
            JOIN profile_media pm ON pm.id = ppm.media_id
            WHERE ppm.project_id = $1
              AND pm.id = $2
              AND pm.owner_user_id = $3
              AND ppm.format = 'photo'
              AND ppm.metadata_verified_at IS NOT NULL
              AND pm.moderation_status = 'pending'
        `, projectID, photoID, owner).Scan(&count)

		if err != nil || count != 1 {
			t.Fatal("Atomic registration persistence failed", err)
		}
	})

	run("03_video_metadata_registration", func(t *testing.T) {
		videoID, err = register(
			owner, projectID, 2, "video", "assisted_editing",
		)

		if err != nil || videoID == 0 {
			t.Fatal("Video registration failed", err)
		}

		var duration int

		err = db.QueryRowContext(ctx, `
            SELECT duration_seconds
            FROM passport_portfolio_media
            WHERE media_id = $1 AND format = 'video'
        `, videoID).Scan(&duration)

		if err != nil || duration != 30 {
			t.Fatal("Video duration persistence failed", err)
		}
	})

	run("04_duplicate_content_prevention", func(t *testing.T) {
		verified, key := metadata(owner, 3, "photo")
		original, _ := metadata(owner, 1, "photo")

		verified.Metadata.ContentSHA256 =
			original.Metadata.ContentSHA256

		_, err := repo.RegisterPromotedPortfolioMedia(
			ctx, owner, projectID, verified, key, "none",
		)

		if !errors.Is(err, ErrPassportMediaDuplicate) {
			t.Fatalf("Duplicate content not rejected: %v", err)
		}
	})

	run("05_cross_account_ownership", func(t *testing.T) {
		_, err := register(
			other, projectID, 4, "photo", "none",
		)

		if !errors.Is(err, ErrPassportForbidden) &&
			!errors.Is(err, ErrPassportNotFound) &&
			!errors.Is(err, ErrPassportMediaOwnership) {
			t.Fatalf("Cross-account attachment not denied: %v", err)
		}
	})

	run("06_subscription_capacity", func(t *testing.T) {
		tx, err := db.BeginTx(ctx, nil)
		if err != nil {
			t.Fatal(err)
		}

		resolver := subscriptionaccess.PassportMediaAccessResolver{}

		tier, err := resolver.ResolvePassportMediaTier(
			ctx, tx, owner,
		)
		tx.Rollback()

		if err != nil {
			t.Fatal(err)
		}

		if tier != "free" {
			t.Fatalf(
				"Expected free fixture entitlement, got %q",
				tier,
			)
		}

		_, err = register(
			owner, projectID, 5, "video", "none",
		)

		if !errors.Is(err, ErrPassportMediaLimit) {
			t.Fatalf("Free video capacity not enforced: %v", err)
		}

		aiMediaID, err = register(
			owner, aiProjectID, 6, "photo", "generated",
		)

		if err != nil {
			t.Fatal(err)
		}

		for _, number := range []int{7, 8, 9} {
			if _, err := register(
				owner, projectID, number, "photo", "none",
			); err != nil {
				t.Fatal(err)
			}
		}

		_, err = register(
			owner, projectID, 10, "photo", "none",
		)

		if !errors.Is(err, ErrPassportMediaLimit) {
			t.Fatalf("Free photo capacity not enforced: %v", err)
		}
	})

	run("07_pending_media_privacy", func(t *testing.T) {
		if _, err := repo.GetPortfolioDownload(
			ctx, owner, photoID, signer,
		); err != nil {
			t.Fatal("Owner access failed", err)
		}

		if _, err := repo.GetPortfolioDownload(
			ctx, admin, photoID, signer,
		); err != nil {
			t.Fatal("Admin access failed", err)
		}

		if _, err := repo.GetPortfolioDownload(
			ctx, client, photoID, signer,
		); !errors.Is(err, ErrPassportNotFound) {
			t.Fatalf("Pending media exposed: %v", err)
		}
	})

	run("08_admin_verification", func(t *testing.T) {
		review := PassportPortfolioReviewRequest{
			Status: "verified",
			Reason: "Previous work evidence confirmed",
		}

		if err := repo.ReviewPortfolioProject(
			ctx, client, projectID, review,
		); !errors.Is(err, ErrPassportForbidden) {
			t.Fatalf("Non-admin review not denied: %v", err)
		}

		if err := repo.ReviewPortfolioProject(
			ctx, admin, projectID, review,
		); err == nil {
			t.Fatal("Unmoderated project was verified")
		}

		var ids []uint

		rows, err := db.QueryContext(ctx, `
            SELECT media_id
            FROM passport_portfolio_media
            WHERE project_id = $1
        `, projectID)

		if err != nil {
			t.Fatal(err)
		}

		for rows.Next() {
			var id uint
			if err := rows.Scan(&id); err != nil {
				rows.Close()
				t.Fatal(err)
			}
			ids = append(ids, id)
		}

		rowErr := rows.Err()
		rows.Close()

		if rowErr != nil {
			t.Fatal(rowErr)
		}

		for _, id := range ids {
			approveMedia(t, id)
		}

		if err := repo.ReviewPortfolioProject(
			ctx, admin, projectID, review,
		); err != nil {
			t.Fatal("Admin verification failed", err)
		}

		if _, err := repo.GetPortfolioDownload(
			ctx, client, photoID, signer,
		); err != nil {
			t.Fatal("Verified media unavailable", err)
		}

		if countRewards(t) != 1 {
			t.Fatal("Multiple files must earn only one project reward")
		}
	})

	run("08B_individual_media_invalidation", func(t *testing.T) {
		changeMedia := func(status string) {
			t.Helper()

			tx, err := db.BeginTx(ctx, nil)
			if err != nil {
				t.Fatal(err)
			}
			defer tx.Rollback()

			_, err = tx.ExecContext(ctx, `
                UPDATE profile_media
                SET moderation_status = $1
                WHERE id = $2
            `, status, photoID)

			if err != nil {
				t.Fatal(err)
			}

			if err := ReconcilePortfolioMediaXPTx(
				ctx, tx, photoID,
			); err != nil {
				t.Fatal(err)
			}

			if err := tx.Commit(); err != nil {
				t.Fatal(err)
			}
		}

		changeMedia("rejected")

		if countRewards(t) != 0 {
			t.Fatal("Rejected media retained portfolio XP")
		}

		if _, err := repo.GetPortfolioDownload(
			ctx, client, photoID, signer,
		); !errors.Is(err, ErrPassportNotFound) {
			t.Fatal("Rejected media remained visible", err)
		}

		changeMedia("approved")

		if countRewards(t) != 1 {
			t.Fatal("Restored media did not restore eligible XP")
		}
	})

	run("09_ai_labelling_and_reward_exclusion", func(t *testing.T) {
		approveMedia(t, aiMediaID)

		if err := repo.ReviewPortfolioProject(
			ctx, admin, aiProjectID,
			PassportPortfolioReviewRequest{
				Status: "verified",
				Reason: "Invalid professional classification",
			},
		); err == nil {
			t.Fatal("AI project incorrectly verified as professional work")
		}

		if err := repo.ReviewPortfolioProject(
			ctx, admin, aiProjectID,
			PassportPortfolioReviewRequest{
				Status: "promotional_only",
				Reason: "AI promotional content approved",
			},
		); err != nil {
			t.Fatal(err)
		}

		result, err := repo.GetPortfolioDownload(
			ctx, client, aiMediaID, signer,
		)

		if err != nil ||
			!result.AIGenerated ||
			result.Classification != "ai_promotion" {
			t.Fatal("AI labelling failed", err)
		}

		if countRewards(t) != 1 {
			t.Fatal("AI promotional content earned portfolio XP eligibility")
		}
	})

	run("10_revocation_and_legacy_isolation", func(t *testing.T) {
		if err := repo.ReviewPortfolioProject(
			ctx, admin, projectID,
			PassportPortfolioReviewRequest{
				Status: "revoked",
				Reason: "Evidence subsequently invalidated",
			},
		); err != nil {
			t.Fatal(err)
		}

		if _, err := repo.GetPortfolioDownload(
			ctx, client, photoID, signer,
		); !errors.Is(err, ErrPassportNotFound) {
			t.Fatalf("Revoked media still accessible: %v", err)
		}

		if countRewards(t) != 0 {
			t.Fatal("Revoked project remains reward eligible")
		}

		var count int

		err := db.QueryRowContext(ctx, `
            SELECT COUNT(*)
            FROM profile_media
            WHERE NOT EXISTS (
                SELECT 1
                FROM passport_portfolio_media ppm
                WHERE ppm.media_id = profile_media.id
            )
            AND owner_user_id = $1
        `, owner).Scan(&count)

		if err != nil || count != 0 {
			t.Fatal("Legacy media isolation failed", err)
		}

		err = db.QueryRowContext(ctx, `
            SELECT COUNT(*)
            FROM passport_portfolio_review_events
            WHERE project_id = $1
        `, projectID).Scan(&count)

		if err != nil || count != 2 {
			t.Fatal("Verification and revocation audit history failed", err)
		}
	})

	run("11_combined_historical_rewards", func(t *testing.T) {
		experienceID, err := repo.SubmitExperience(
			ctx, owner, PassportExperienceRequest{
				ClaimedYears:    20,
				EvidenceSummary: "Historical experience acceptance",
			},
		)
		if err != nil {
			t.Fatal(err)
		}

		if err := repo.ReviewEvidence(
			ctx, admin, experienceID, "experience",
			PassportEvidenceReview{
				Status:        "verified",
				VerifiedYears: 20,
				Reason:        "Experience confirmed",
			},
		); err != nil {
			t.Fatal(err)
		}

		for i := 0; i < 6; i++ {
			referenceID, err := repo.SubmitReference(
				ctx, owner, PassportReferenceRequest{
					RefereeName: fmt.Sprintf("Referee %d", i),
					RefereeEmail: fmt.Sprintf(
						"reference-%d-%d@example.invalid", owner, i,
					),
					Relationship:     "Previous client",
					ReferenceSummary: "Professional work confirmed",
					ConsentConfirmed: true,
				},
			)
			if err != nil {
				t.Fatal(err)
			}

			if err := repo.ReviewEvidence(
				ctx, admin, referenceID, "reference",
				PassportEvidenceReview{
					Status:     "verified",
					IsPositive: true,
					Reason:     "Reference confirmed",
				},
			); err != nil {
				t.Fatal(err)
			}
		}

		rewards, err := repo.GetVerifiedHistoricalRewards(ctx, owner)
		if err != nil {
			t.Fatal(err)
		}

		if rewards.ExperienceXP != 5 ||
			rewards.ReferencesXP != 5 ||
			rewards.TotalXP != 10 {
			t.Fatalf("Unexpected combined rewards: %+v", rewards)
		}

		capped := ResolvePassportHistoricalRewards(20, 6, 6, 6)

		if capped.TotalXP != 15 ||
			capped.PortfolioXP != 5 {
			t.Fatalf("Historical reward cap failed: %+v", capped)
		}
	})

	run("12_concurrent_reconciliation", func(t *testing.T) {
		start := make(chan struct{})
		results := make(chan error, 10)

		var before int

		if err := db.QueryRowContext(ctx, `
            SELECT COUNT(*)
            FROM passport_historical_xp_events
            WHERE user_id = $1
        `, owner).Scan(&before); err != nil {
			t.Fatal(err)
		}

		for i := 0; i < 10; i++ {
			go func() {
				<-start

				rewards, err := repo.ReconcileHistoricalXP(
					ctx, owner, "Concurrent acceptance",
				)

				if err == nil && rewards.TotalXP != 10 {
					err = fmt.Errorf(
						"Unexpected concurrent XP: %d",
						rewards.TotalXP,
					)
				}

				results <- err
			}()
		}

		close(start)

		for i := 0; i < 10; i++ {
			if err := <-results; err != nil {
				t.Fatal(err)
			}
		}

		var total, events, delta int

		err := db.QueryRowContext(ctx, `
            SELECT total_xp,
                (SELECT COUNT(*)
                 FROM passport_historical_xp_events
                 WHERE user_id = $1),
                (SELECT COALESCE(SUM(xp_delta), 0)
                 FROM passport_historical_xp_events
                 WHERE user_id = $1)
            FROM passport_historical_xp
            WHERE user_id = $1
        `, owner).Scan(&total, &events, &delta)

		if err != nil {
			t.Fatal(err)
		}

		if total != 10 || delta != total || events != before {
			t.Fatal("Concurrent reconciliation duplicated rewards")
		}
	})
}
