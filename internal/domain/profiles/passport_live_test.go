package profiles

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

func TestPassportLiveAcceptance(t *testing.T) {
	dsn := os.Getenv("JOBIRA_PASSPORT_TEST_DATABASE_URL")
	if dsn == "" {
		t.Skip("Passport test database not configured")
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

	if database != "jobira_test" {
		t.Fatal("wrong database")
	}

	if err := db.QueryRowContext(ctx,
		"SELECT version, dirty FROM schema_migrations",
	).Scan(&version, &dirty); err != nil {
		t.Fatal(err)
	}

	if (version != 68 && version != 74) || dirty {
		t.Fatal("expected clean migration 68")
	}

	stamp := time.Now().UnixNano()

	createUser := func(role, family, label string) uint {
		t.Helper()

		email := fmt.Sprintf(
			"passport.%s.%d@example.invalid", label, stamp,
		)

		var id uint

		err := db.QueryRowContext(ctx, `
            INSERT INTO users (
                full_name, email, password_hash,
                role, account_family, account_status
            )
            VALUES ($1,$2,'disabled-test-login',$3,$4,'active')
            RETURNING id
        `, "Passport Test "+label, email, role, family).Scan(&id)

		if err != nil {
			t.Fatal(err)
		}

		t.Cleanup(func() {
			_, err := db.ExecContext(context.Background(), `
                DELETE FROM users
                WHERE id = $1 AND email = $2
            `, id, email)

			if err != nil {
				t.Errorf("fixture cleanup failed: %v", err)
			}
		})

		return id
	}

	owner := createUser("cleaner", "solo", "owner")
	outsider := createUser("cleaner", "solo", "outsider")
	client := createUser("client", "household", "client")

	repo := NewPassportRepository(db)

	start := "2020-01-01"
	end := "2024-01-01"

	employment := PassportEntryRequest{
		EntryType:    "employment",
		Title:        "Professional Cleaner",
		Organisation: "Test Cleaning Company",
		Description:  "Domestic and commercial cleaning",
		StartedOn:    &start,
		EndedOn:      &end,
	}

	var entryID uint

	if !t.Run("01_create_private_employment", func(t *testing.T) {
		entry, err := repo.Save(ctx, owner, 0, employment)
		if err != nil {
			t.Fatal(err)
		}

		if entry.ID == 0 ||
			entry.IsVisible ||
			entry.UserID != owner ||
			entry.VerificationStatus != "self_reported" {
			t.Fatalf("unexpected entry: %+v", entry)
		}

		entryID = entry.ID
	}) {
		return
	}

	t.Run("02_owner_can_view_private_entry", func(t *testing.T) {
		entries, err := repo.List(ctx, owner, owner)
		if err != nil || len(entries) != 1 {
			t.Fatalf("entries=%v error=%v", entries, err)
		}
	})

	t.Run("03_private_entry_hidden_from_others", func(t *testing.T) {
		for _, viewer := range []uint{outsider, client} {
			entries, err := repo.List(ctx, viewer, owner)
			if err != nil || len(entries) != 0 {
				t.Fatalf("private entry exposed: %v %v", entries, err)
			}
		}
	})

	t.Run("04_unauthorized_mutations_denied", func(t *testing.T) {
		_, err := repo.Save(ctx, outsider, entryID, employment)
		if !errors.Is(err, ErrPassportNotFound) {
			t.Fatalf("unexpected update result: %v", err)
		}

		err = repo.Delete(ctx, outsider, entryID)
		if !errors.Is(err, ErrPassportNotFound) {
			t.Fatalf("unexpected delete result: %v", err)
		}

		_, err = repo.Save(ctx, client, 0, employment)
		if !errors.Is(err, ErrPassportForbidden) {
			t.Fatalf("client creation not denied: %v", err)
		}
	})

	t.Run("05_owner_update_and_publish", func(t *testing.T) {
		employment.IsVisible = true
		employment.Title = "Senior Cleaner"

		entry, err := repo.Save(ctx, owner, entryID, employment)
		if err != nil {
			t.Fatal(err)
		}

		if entry.Title != "Senior Cleaner" || !entry.IsVisible {
			t.Fatalf("update not preserved: %+v", entry)
		}

		entries, err := repo.List(ctx, client, owner)
		if err != nil || len(entries) != 1 ||
			entries[0].ID != entryID {
			t.Fatalf("published entry unavailable: %v %v", entries, err)
		}
	})

	t.Run("06_skills_and_qualifications", func(t *testing.T) {
		for _, req := range []PassportEntryRequest{
			{EntryType: "skill", Title: "Deep cleaning"},
			{EntryType: "qualification", Title: "COSHH training"},
		} {
			entry, err := repo.Save(ctx, owner, 0, req)
			if err != nil {
				t.Fatal(err)
			}

			if entry.VerificationStatus != "self_reported" {
				t.Fatal("incorrect verification status")
			}
		}

		entries, err := repo.List(ctx, owner, owner)
		if err != nil || len(entries) != 3 {
			t.Fatalf("expected three entries: %v %v", entries, err)
		}
	})

	t.Run("07_unpublish_and_delete", func(t *testing.T) {
		employment.IsVisible = false

		if _, err := repo.Save(ctx, owner, entryID, employment); err != nil {
			t.Fatal(err)
		}

		entries, err := repo.List(ctx, client, owner)
		if err != nil || len(entries) != 0 {
			t.Fatal("unpublished entry remains visible")
		}

		if err := repo.Delete(ctx, owner, entryID); err != nil {
			t.Fatal(err)
		}

		entries, err = repo.List(ctx, owner, owner)
		if err != nil || len(entries) != 2 {
			t.Fatalf("delete failed: %v %v", entries, err)
		}
	})
}
