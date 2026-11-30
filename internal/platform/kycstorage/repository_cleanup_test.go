package kycstorage

import (
	"context"
	"database/sql"
	"errors"
	"regexp"
	"testing"
	"time"

	"github.com/DATA-DOG/go-sqlmock"
)

func TestListCleanupCandidates(t *testing.T) {
	now := time.Now().UTC()
	cutoff := now.Add(-24 * time.Hour)

	t.Run("returns eligible candidates", func(t *testing.T) {
		db, mock, err := sqlmock.New()
		if err != nil {
			t.Fatal(err)
		}
		defer db.Close()

		rows := sqlmock.NewRows([]string{
			"id", "object_key", "version_id", "status", "expires_at",
		}).
			AddRow(
				10,
				"kyc/users/42/0123456789abcdef0123456789abcdef.pdf",
				"",
				UploadStatusPending,
				now.Add(-48*time.Hour),
			).
			AddRow(
				11,
				"kyc/users/42/abcdef0123456789abcdef0123456789.pdf",
				"version-123",
				UploadStatusVerified,
				now.Add(-36*time.Hour),
			)

		mock.ExpectQuery(regexp.QuoteMeta(
			"SELECT ku.id, ku.object_key, COALESCE(ku.version_id, ''), ku.status, ku.expires_at",
		)).
			WithArgs(cutoff, 100).
			WillReturnRows(rows)

		candidates, err := NewSQLRepository(db).
			ListCleanupCandidates(context.Background(), cutoff, 100)

		if err != nil {
			t.Fatal(err)
		}
		if len(candidates) != 2 {
			t.Fatalf("got %d candidates, want 2", len(candidates))
		}
		if candidates[0].Status != UploadStatusPending ||
			candidates[1].Status != UploadStatusVerified {
			t.Fatalf("unexpected candidates: %+v", candidates)
		}
		if candidates[1].VersionID != "version-123" {
			t.Fatalf("unexpected version ID: %q", candidates[1].VersionID)
		}
		if err := mock.ExpectationsWereMet(); err != nil {
			t.Fatal(err)
		}
	})

	t.Run("rejects invalid parameters", func(t *testing.T) {
		db, mock, err := sqlmock.New()
		if err != nil {
			t.Fatal(err)
		}
		defer db.Close()

		repo := NewSQLRepository(db)

		for _, tc := range []struct {
			ctx    context.Context
			cutoff time.Time
			limit  int
		}{
			{context.Background(), time.Time{}, 100},
			{context.Background(), cutoff, 0},
			{context.Background(), cutoff, 501},
			{nil, cutoff, 100},
		} {
			_, err := repo.ListCleanupCandidates(tc.ctx, tc.cutoff, tc.limit)
			if !errors.Is(err, ErrInvalidCleanupQuery) {
				t.Fatalf("expected invalid query error, got %v", err)
			}
		}

		var nilRepo *SQLRepository
		_, err = nilRepo.ListCleanupCandidates(context.Background(), cutoff, 100)
		if !errors.Is(err, ErrInvalidCleanupQuery) {
			t.Fatalf("expected nil repository error, got %v", err)
		}

		_, err = NewSQLRepository((*sql.DB)(nil)).
			ListCleanupCandidates(context.Background(), cutoff, 100)
		if !errors.Is(err, ErrInvalidCleanupQuery) {
			t.Fatalf("expected nil database error, got %v", err)
		}

		if err := mock.ExpectationsWereMet(); err != nil {
			t.Fatal(err)
		}
	})

	t.Run("propagates database errors", func(t *testing.T) {
		db, mock, err := sqlmock.New()
		if err != nil {
			t.Fatal(err)
		}
		defer db.Close()

		expected := errors.New("database unavailable")

		mock.ExpectQuery("SELECT").
			WithArgs(cutoff, 100).
			WillReturnError(expected)

		_, err = NewSQLRepository(db).
			ListCleanupCandidates(context.Background(), cutoff, 100)

		if !errors.Is(err, expected) {
			t.Fatalf("expected database error, got %v", err)
		}
		if err := mock.ExpectationsWereMet(); err != nil {
			t.Fatal(err)
		}
	})
}
