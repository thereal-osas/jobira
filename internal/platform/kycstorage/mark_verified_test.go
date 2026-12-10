package kycstorage

import (
	"context"
	"errors"
	"regexp"
	"testing"

	"github.com/DATA-DOG/go-sqlmock"
)

func TestSQLRepositoryMarkVerified(t *testing.T) {
	const objectKey = "kyc/users/42/0123456789abcdef0123456789abcdef.pdf"

	tests := []struct {
		name         string
		requestedBy  uint
		rowsAffected int64
		wantErr      error
	}{
		{
			name:         "verifies pending upload",
			requestedBy:  42,
			rowsAffected: 1,
		},
		{
			name:         "rejects already verified or expired upload",
			requestedBy:  42,
			rowsAffected: 0,
			wantErr:      ErrUploadTransition,
		},
		{
			name:         "rejects different uploader",
			requestedBy:  99,
			rowsAffected: 0,
			wantErr:      ErrUploadTransition,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			db, mock, err := sqlmock.New()
			if err != nil {
				t.Fatal(err)
			}
			defer db.Close()

			// Require the uploader ownership predicate in the SQL.
			query := `(?s)UPDATE public\.kyc_uploads.*` +
				`version_id = \$6.*` +
				`requested_by = \$4.*` +
				`object_key = \$5.*` +
				`status = 'pending'.*` +
				`version_id IS NULL.*` +
				`expires_at > NOW\(\)`

			mock.ExpectExec(query).
				WithArgs(
					uint(7),
					"users",
					uint(42),
					tt.requestedBy,
					objectKey,
					"version-123",
				).
				WillReturnResult(
					sqlmock.NewResult(0, tt.rowsAffected),
				)

			repo := NewSQLRepository(db)

			err = repo.MarkVerified(
				context.Background(),
				7,
				"users",
				42,
				tt.requestedBy,
				objectKey,
				"version-123",
			)

			if tt.wantErr != nil {
				if !errors.Is(err, tt.wantErr) {
					t.Fatalf("expected %v, got %v", tt.wantErr, err)
				}
			} else if err != nil {
				t.Fatalf("MarkVerified: %v", err)
			}

			if err := mock.ExpectationsWereMet(); err != nil {
				t.Fatal(err)
			}
		})
	}

	t.Run("rejects invalid version ID", func(t *testing.T) {
		db, mock, err := sqlmock.New()
		if err != nil {
			t.Fatal(err)
		}
		defer db.Close()

		err = NewSQLRepository(db).MarkVerified(
			context.Background(),
			7,
			"users",
			42,
			42,
			objectKey,
			"null",
		)

		if !errors.Is(err, ErrInvalidUploadRecord) {
			t.Fatalf("expected ErrInvalidUploadRecord, got %v", err)
		}

		if err := mock.ExpectationsWereMet(); err != nil {
			t.Fatal(err)
		}
	})

	t.Run("rejects incorrect owner", func(t *testing.T) {
		db, mock, err := sqlmock.New()
		if err != nil {
			t.Fatal(err)
		}
		defer db.Close()

		err = NewSQLRepository(db).MarkVerified(
			context.Background(),
			7,
			"users",
			99,
			42,
			objectKey,
			"version-123",
		)

		if !errors.Is(err, ErrInvalidUploadRecord) {
			t.Fatalf("expected ErrInvalidUploadRecord, got %v", err)
		}

		if err := mock.ExpectationsWereMet(); err != nil {
			t.Fatal(err)
		}
	})

	t.Run("rejects zero uploader", func(t *testing.T) {
		db, _, err := sqlmock.New()
		if err != nil {
			t.Fatal(err)
		}
		defer db.Close()

		err = NewSQLRepository(db).MarkVerified(
			context.Background(),
			7,
			"users",
			42,
			0,
			objectKey,
			"version-123",
		)

		if !errors.Is(err, ErrInvalidUploadRecord) {
			t.Fatalf("expected ErrInvalidUploadRecord, got %v", err)
		}
	})
}

// Ensure regexp is available for additional exact SQL expectations.
var _ = regexp.QuoteMeta
