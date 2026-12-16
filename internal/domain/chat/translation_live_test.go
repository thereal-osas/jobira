package chat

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

func TestLiveTranslationPreferences(t *testing.T) {
	dsn := os.Getenv("JOBIRA_TRANSLATION_TEST_DATABASE_URL")

	if dsn == "" {
		t.Skip("isolated translation test database required")
	}

	parsed, err := url.Parse(dsn)

	if err != nil ||
		parsed.Hostname() != "localhost" ||
		parsed.Port() != "5433" ||
		parsed.Path != "/jobira_talent_test_20261212182541" {
		t.Fatal("unsafe database configuration")
	}

	db, err := sql.Open("postgres", dsn)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()

	ctx, cancel := context.WithTimeout(
		context.Background(), 30*time.Second,
	)
	defer cancel()

	var database string
	var version int
	var dirty bool

	err = db.QueryRowContext(ctx, `
        SELECT current_database(),version,dirty
        FROM schema_migrations
    `).Scan(&database, &version, &dirty)

	if err != nil || database != "jobira_talent_test_20261212182541" ||
		version != 78 || dirty {
		t.Fatalf("unsafe migration state: %v", err)
	}

	email := fmt.Sprintf(
		"220d-translation-%d@example.invalid",
		time.Now().UnixNano(),
	)

	var userID uint

	err = db.QueryRowContext(ctx, `
        INSERT INTO users (
            full_name,email,password_hash,
            role,account_family,account_status
        )
        VALUES (
            '220D Translation Fixture',$1,'fixture',
            'cleaner','solo','active'
        )
        RETURNING id
    `, email).Scan(&userID)

	if err != nil {
		t.Fatal(err)
	}

	defer func() {
		cleanup, cancel := context.WithTimeout(
			context.Background(), 10*time.Second,
		)
		defer cancel()

		if _, err := db.ExecContext(cleanup,
			"DELETE FROM users WHERE id=$1 AND email=$2",
			userID, email,
		); err != nil {
			t.Errorf("fixture cleanup: %v", err)
		}
	}()

	service := NewTranslationService(db, nil)

	t.Run("default_preference", func(t *testing.T) {
		p, err := service.GetPreference(ctx, userID)
		if err != nil ||
			p.PreferredLanguage != "en" ||
			p.AutomaticTranslation {
			t.Fatalf("preference=%+v err=%v", p, err)
		}
	})

	t.Run("save_and_retrieve", func(t *testing.T) {
		p, err := service.SavePreference(
			ctx, userID, LanguagePreference{
				PreferredLanguage:    "PT-br",
				AutomaticTranslation: true,
			},
		)

		if err != nil || p.PreferredLanguage != "pt-BR" {
			t.Fatalf("save=%+v err=%v", p, err)
		}

		stored, err := service.GetPreference(ctx, userID)

		if err != nil || stored != p {
			t.Fatalf("stored=%+v err=%v", stored, err)
		}
	})

	t.Run("change_language_and_disable", func(t *testing.T) {
		p, err := service.SavePreference(
			ctx, userID, LanguagePreference{
				PreferredLanguage:    "fr",
				AutomaticTranslation: false,
			},
		)

		if err != nil || p.AutomaticTranslation ||
			p.PreferredLanguage != "fr" {
			t.Fatalf("preference=%+v err=%v", p, err)
		}

		var count int

		err = db.QueryRowContext(ctx, `
            SELECT COUNT(*)
            FROM chat_language_preferences
            WHERE user_id=$1
              AND preferred_language='fr'
              AND automatic_translation=false
        `, userID).Scan(&count)

		if err != nil || count != 1 {
			t.Fatalf("rows=%d err=%v", count, err)
		}
	})

	t.Run("invalid_language_preserves_preference", func(t *testing.T) {
		_, err := service.SavePreference(
			ctx, userID, LanguagePreference{
				PreferredLanguage:    "invalid-language",
				AutomaticTranslation: true,
			},
		)

		if !errors.Is(err, ErrInvalidInput) {
			t.Fatalf("unexpected error: %v", err)
		}

		p, err := service.GetPreference(ctx, userID)

		if err != nil || p.PreferredLanguage != "fr" ||
			p.AutomaticTranslation {
			t.Fatalf("preference=%+v err=%v", p, err)
		}
	})

	t.Run("unknown_account_denied", func(t *testing.T) {
		_, err := service.GetPreference(ctx, 2147483647)

		if !errors.Is(err, ErrForbidden) {
			t.Fatalf("unexpected error: %v", err)
		}

		_, err = service.SavePreference(
			ctx, 2147483647, LanguagePreference{
				PreferredLanguage:    "fr",
				AutomaticTranslation: true,
			},
		)

		if !errors.Is(err, ErrForbidden) {
			t.Fatalf("unexpected error: %v", err)
		}
	})
}
