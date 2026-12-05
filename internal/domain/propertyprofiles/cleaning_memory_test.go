package propertyprofiles

import (
	"context"
	"database/sql"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/DATA-DOG/go-sqlmock"
)

func TestPropertyCleaningMemoryAcceptance(t *testing.T) {
	ctx := context.Background()
	now := time.Now().UTC()

	columns := []string{
		"id", "name", "cleaning_instructions", "updated_at",
	}

	readPattern := `(?s)SELECT.*p.cleaning_instructions.*FROM property_profiles p.*p.id = \$1.*p.owner_user_id = \$2.*p.company_id IS NULL.*p.is_active = TRUE.*personal_cleaning.*u.role = 'client'.*u.account_family = 'household'.*u.account_status = 'active'`

	ownerPattern := `(?s)SELECT id.*FROM users.*id = \$1.*role = 'client'.*account_family = 'household'.*account_status = 'active'.*FOR SHARE`

	updatePattern := `(?s)UPDATE property_profiles AS p.*SET cleaning_instructions = NULLIF.*p.id = \$1.*p.owner_user_id = \$2.*p.company_id IS NULL.*p.is_active = TRUE.*personal_cleaning.*RETURNING`

	setup := func(t *testing.T) (*SQLRepository, sqlmock.Sqlmock) {
		t.Helper()

		db, mock, err := sqlmock.New()
		if err != nil {
			t.Fatal(err)
		}

		t.Cleanup(func() {
			if err := mock.ExpectationsWereMet(); err != nil {
				t.Error(err)
			}
			db.Close()
		})

		return NewSQLRepository(db), mock
	}

	t.Run("01_invalid_identifiers", func(t *testing.T) {
		repo := NewSQLRepository(nil)

		for _, ids := range [][2]uint{
			{0, 1}, {1, 0}, {0, 0},
		} {
			_, err := repo.GetPropertyCleaningMemory(
				ctx, ids[0], ids[1],
			)

			if !errors.Is(err, ErrInvalidInput) {
				t.Fatalf("Invalid read identifiers: %v", err)
			}

			_, err = repo.UpdateCleaningPreferences(
				ctx, ids[0], ids[1],
				CleaningPreferenceRequest{},
			)

			if !errors.Is(err, ErrInvalidInput) {
				t.Fatalf("Invalid update identifiers: %v", err)
			}
		}
	})

	t.Run("02_preference_normalization", func(t *testing.T) {
		req, err := normalizeCleaningPreferences(
			CleaningPreferenceRequest{
				CleaningInstructions: "  Kitchen first\nUse mild products  ",
			},
		)

		if err != nil ||
			req.CleaningInstructions !=
				"Kitchen first\nUse mild products" {
			t.Fatalf("Incorrect normalization: %+v %v", req, err)
		}
	})

	t.Run("03_unicode_length_boundary", func(t *testing.T) {
		for _, n := range []int{4000, 4001} {
			_, err := normalizeCleaningPreferences(
				CleaningPreferenceRequest{
					CleaningInstructions: strings.Repeat("é", n),
				},
			)

			if n == 4000 && err != nil {
				t.Fatal(err)
			}

			if n == 4001 && !errors.Is(err, ErrInvalidInput) {
				t.Fatal("Oversized preference accepted")
			}
		}
	})

	t.Run("04_invalid_text_rejection", func(t *testing.T) {
		for _, value := range []string{
			"invalid\x00text",
			string([]byte{0xff}),
		} {
			_, err := normalizeCleaningPreferences(
				CleaningPreferenceRequest{
					CleaningInstructions: value,
				},
			)

			if !errors.Is(err, ErrInvalidInput) {
				t.Fatalf("Invalid text accepted: %v", err)
			}
		}
	})

	t.Run("05_owner_memory_retrieval", func(t *testing.T) {
		repo, mock := setup(t)

		mock.ExpectQuery(readPattern).
			WithArgs(10, 1).
			WillReturnRows(
				sqlmock.NewRows(columns).
					AddRow(10, "Home", "Kitchen first", now),
			)

		result, err := repo.GetPropertyCleaningMemory(ctx, 1, 10)

		if err != nil ||
			result.PropertyID != 10 ||
			result.PropertyName != "Home" ||
			result.CleaningInstructions != "Kitchen first" ||
			!result.UpdatedAt.Equal(now) {
			t.Fatalf("Incorrect memory: %+v %v", result, err)
		}
	})

	t.Run("06_cross_property_and_family_denial", func(t *testing.T) {
		repo, mock := setup(t)

		mock.ExpectQuery(readPattern).
			WithArgs(10, 2).
			WillReturnError(sql.ErrNoRows)

		_, err := repo.GetPropertyCleaningMemory(ctx, 2, 10)

		if !errors.Is(err, ErrPropertyNotFound) {
			t.Fatalf("Unauthorized memory read: %v", err)
		}
	})

	t.Run("07_atomic_preference_update", func(t *testing.T) {
		repo, mock := setup(t)

		mock.ExpectBegin()

		mock.ExpectQuery(ownerPattern).
			WithArgs(1).
			WillReturnRows(
				sqlmock.NewRows([]string{"id"}).AddRow(1),
			)

		mock.ExpectQuery(updatePattern).
			WithArgs(10, 1, "Bathroom first").
			WillReturnRows(
				sqlmock.NewRows(columns).
					AddRow(10, "Home", "Bathroom first", now),
			)

		mock.ExpectCommit()

		result, err := repo.UpdateCleaningPreferences(
			ctx, 1, 10,
			CleaningPreferenceRequest{
				CleaningInstructions: " Bathroom first ",
			},
		)

		if err != nil ||
			result.CleaningInstructions != "Bathroom first" {
			t.Fatalf("Update failed: %+v %v", result, err)
		}
	})

	t.Run("08_clear_saved_preferences", func(t *testing.T) {
		repo, mock := setup(t)

		mock.ExpectBegin()

		mock.ExpectQuery(ownerPattern).
			WithArgs(1).
			WillReturnRows(
				sqlmock.NewRows([]string{"id"}).AddRow(1),
			)

		mock.ExpectQuery(updatePattern).
			WithArgs(10, 1, "").
			WillReturnRows(
				sqlmock.NewRows(columns).
					AddRow(10, "Home", "", now),
			)

		mock.ExpectCommit()

		result, err := repo.UpdateCleaningPreferences(
			ctx, 1, 10, CleaningPreferenceRequest{},
		)

		if err != nil || result.CleaningInstructions != "" {
			t.Fatalf("Clearing preferences failed: %+v %v", result, err)
		}
	})

	t.Run("09_inactive_and_unauthorized_mutation", func(t *testing.T) {
		repo, mock := setup(t)

		mock.ExpectBegin()

		mock.ExpectQuery(ownerPattern).
			WithArgs(2).
			WillReturnError(sql.ErrNoRows)

		mock.ExpectRollback()

		_, err := repo.UpdateCleaningPreferences(
			ctx, 2, 10, CleaningPreferenceRequest{},
		)

		if !errors.Is(err, ErrPropertyNotFound) {
			t.Fatalf("Inactive owner accepted: %v", err)
		}

		mock.ExpectBegin()

		mock.ExpectQuery(ownerPattern).
			WithArgs(1).
			WillReturnRows(
				sqlmock.NewRows([]string{"id"}).AddRow(1),
			)

		mock.ExpectQuery(updatePattern).
			WithArgs(20, 1, "").
			WillReturnError(sql.ErrNoRows)

		mock.ExpectRollback()

		_, err = repo.UpdateCleaningPreferences(
			ctx, 1, 20, CleaningPreferenceRequest{},
		)

		if !errors.Is(err, ErrPropertyNotFound) {
			t.Fatalf("Unauthorized property mutation: %v", err)
		}
	})

	t.Run("10_database_failure_propagation", func(t *testing.T) {
		repo, mock := setup(t)
		failure := errors.New("database unavailable")

		mock.ExpectQuery(readPattern).
			WithArgs(10, 1).
			WillReturnError(failure)

		_, err := repo.GetPropertyCleaningMemory(ctx, 1, 10)

		if !errors.Is(err, failure) {
			t.Fatalf("Read failure suppressed: %v", err)
		}

		mock.ExpectBegin()

		mock.ExpectQuery(ownerPattern).
			WithArgs(1).
			WillReturnRows(
				sqlmock.NewRows([]string{"id"}).AddRow(1),
			)

		mock.ExpectQuery(updatePattern).
			WithArgs(10, 1, "").
			WillReturnError(failure)

		mock.ExpectRollback()

		_, err = repo.UpdateCleaningPreferences(
			ctx, 1, 10, CleaningPreferenceRequest{},
		)

		if !errors.Is(err, failure) {
			t.Fatalf("Write failure suppressed: %v", err)
		}
	})
}
