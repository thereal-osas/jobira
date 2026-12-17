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

	profilesdomain "github.com/rodrigueghenda/jobira/internal/domain/profiles"
	"github.com/rodrigueghenda/jobira/internal/platform/kycstorage"
	"github.com/rodrigueghenda/jobira/internal/security/identity"
)

type stubLinker struct{ record kycstorage.UploadRecord }

func (s *stubLinker) CreateDownloadLink(
	_ context.Context,
	record kycstorage.UploadRecord,
) (string, time.Time, error) {
	s.record = record
	return "https://example.invalid/doc", time.Now().Add(time.Minute), nil
}

// An approved ID check alone makes a professional verified; DBS and right to
// work never do. Runs against the throwaway database from
// scripts/setup-test-databases.sh.
func TestIdentityBadgeLive(t *testing.T) {
	dsn := os.Getenv("JOBIRA_TEST_DATABASE_URL")
	if dsn == "" {
		t.Skip("JOBIRA_TEST_DATABASE_URL not set")
	}

	db, err := sql.Open("postgres", dsn)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()

	var database string
	if err := db.QueryRow("SELECT current_database()").Scan(&database); err != nil {
		t.Fatal(err)
	}
	if database != "jobira_test" {
		t.Fatalf("refusing to run on %q", database)
	}

	ctx := context.Background()
	stamp := time.Now().UnixNano()

	newUser := func(label, role string, family any) uint {
		t.Helper()
		var id uint
		err := db.QueryRow(`
            INSERT INTO users (full_name, email, password_hash, role, account_family, account_status)
            VALUES ($1, $2, 'not-a-password', $3, $4, 'active')
            RETURNING id
        `, label, fmt.Sprintf("badge-%s-%d@example.invalid", label, stamp), role, family).Scan(&id)
		if err != nil {
			t.Fatal(err)
		}
		return id
	}

	adminID := newUser("admin", "admin", nil)
	withProfile := newUser("with-profile", "cleaner", "solo")
	laterProfile := newUser("later-profile", "cleaner", "duo")

	repo := NewSQLRepository(db)
	profiles := profilesdomain.NewSQLRepository(db)
	adminCtx := identity.WithUser(ctx, identity.UserIdentity{UserID: adminID, Role: "admin"})

	createProfile := func(userID uint) {
		t.Helper()
		if err := profiles.Create(ctx, &profilesdomain.CleanerProfile{
			UserID:             userID,
			AvailabilityStatus: "available_immediately",
			Location:           "Manchester",
			Country:            "UK",
		}); err != nil {
			t.Fatal(err)
		}
	}

	approve := func(userID uint, verificationType string) {
		t.Helper()
		request := &VerificationRequest{
			UserID:           userID,
			VerificationType: verificationType,
			Status:           StatusPending,
		}
		if err := repo.Create(ctx, request); err != nil {
			t.Fatal(err)
		}
		if err := repo.ReviewWithEvidence(ctx, request.ID, adminID, ReviewVerificationRequest{Status: StatusApproved}); err != nil {
			t.Fatal(err)
		}
	}

	verified := func(userID uint) bool {
		t.Helper()
		profile, err := profiles.GetByUserID(ctx, userID)
		if err != nil {
			t.Fatal(err)
		}
		return profile.IsVerified && profile.VerificationStatus == "verified"
	}

	createProfile(withProfile)
	approve(withProfile, VerificationTypeDBS)
	approve(withProfile, VerificationTypeRightToWork)

	if verified(withProfile) {
		t.Fatal("DBS and right to work must not verify a profile on their own")
	}

	err = profiles.UpdateVerificationStatus(adminCtx, withProfile, "verified", true)
	if !errors.Is(err, profilesdomain.ErrIdentityCheckRequired) {
		t.Fatalf("expected ErrIdentityCheckRequired, got %v", err)
	}

	approve(withProfile, VerificationTypeID)

	if !verified(withProfile) {
		t.Fatal("an approved ID check must verify the profile")
	}

	approve(laterProfile, VerificationTypeID)
	createProfile(laterProfile)

	if !verified(laterProfile) {
		t.Fatal("a profile created after the ID check was approved must be verified")
	}

	var points int
	if err := db.QueryRow(`
        SELECT COALESCE(SUM(points), 0)
        FROM xp_ledger
        WHERE actor_id = $1 AND event_code = 'verified_credential'
    `, withProfile).Scan(&points); err != nil {
		t.Fatal(err)
	}
	if points != 15 {
		t.Fatalf("expected 5 points for each of 3 documents, got %d", points)
	}

	// Opening the stored document returns the checked version and is audited.
	var uploadID uint
	key := fmt.Sprintf("kyc/users/%d/%032x.pdf", withProfile, stamp)
	if err := db.QueryRow(`
        INSERT INTO kyc_uploads (
            owner_type, owner_id, user_id, requested_by, object_key,
            content_type, size_bytes, version_id, status, expires_at
        )
        VALUES ('users', $1, $1, $1, $2, 'application/pdf', 1024, 'v1', 'verified', NOW() + INTERVAL '1 day')
        RETURNING id
    `, withProfile, key).Scan(&uploadID); err != nil {
		t.Fatal(err)
	}

	request := &VerificationRequest{
		UserID:           withProfile,
		VerificationType: VerificationTypeInsurance,
		Status:           StatusPending,
	}
	if err := repo.CreateWithVerifiedUpload(ctx, request, VerifiedUploadReference{
		UploadID: uploadID, OwnerType: "users", OwnerID: withProfile, ObjectKey: key, VersionID: "v1",
	}); err != nil {
		t.Fatal(err)
	}

	service := NewService(repo)

	if _, err := service.OpenDocument(ctx, request.ID, adminID); !errors.Is(err, ErrDocumentStorageUnavailable) {
		t.Fatalf("expected ErrDocumentStorageUnavailable, got %v", err)
	}

	linker := &stubLinker{}
	service.SetDocumentLinker(linker)

	link, err := service.OpenDocument(ctx, request.ID, adminID)
	if err != nil {
		t.Fatal(err)
	}
	if link.URL == "" || linker.record.ObjectKey != key || linker.record.VersionID != "v1" {
		t.Fatalf("wrong document: %+v", linker.record)
	}

	var views int
	if err := db.QueryRow(`
        SELECT COUNT(*) FROM admin_audit_logs
        WHERE admin_user_id = $1 AND action = 'verification.document_view' AND target_id = $2
    `, adminID, request.ID).Scan(&views); err != nil {
		t.Fatal(err)
	}
	if views != 1 {
		t.Fatalf("expected one audited view, got %d", views)
	}
}
