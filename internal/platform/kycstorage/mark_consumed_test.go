package kycstorage

import (
	"context"
	"errors"
	"regexp"
	"testing"

	"github.com/DATA-DOG/go-sqlmock"
)

func TestSQLRepositoryMarkConsumed(t *testing.T) {
	const objectKey = "kyc/users/42/0123456789abcdef0123456789abcdef.pdf"

	tests := []struct {
		name         string
		rowsAffected int64
		wantErr      error
	}{
		{
			name:         "consumes verified upload",
			rowsAffected: 1,
		},
		{
			name:         "rejects already consumed or ineligible upload",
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

			mock.ExpectExec(regexp.QuoteMeta(
				"UPDATE public.kyc_uploads",
			)).
				WithArgs(
					uint(7),
					"users",
					uint(42),
					objectKey,
					"version-123",
				).
				WillReturnResult(
					sqlmock.NewResult(0, tt.rowsAffected),
				)

			err = NewSQLRepository(db).MarkConsumed(
				context.Background(),
				7,
				"users",
				42,
				objectKey,
				"version-123",
			)

			if tt.wantErr != nil {
				if !errors.Is(err, tt.wantErr) {
					t.Fatalf("expected %v, got %v", tt.wantErr, err)
				}
			} else if err != nil {
				t.Fatalf("MarkConsumed: %v", err)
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

		err = NewSQLRepository(db).MarkConsumed(
			context.Background(),
			7,
			"users",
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

		err = NewSQLRepository(db).MarkConsumed(
			context.Background(),
			7,
			"users",
			99,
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

	t.Run("propagates database error", func(t *testing.T) {
		db, mock, err := sqlmock.New()
		if err != nil {
			t.Fatal(err)
		}
		defer db.Close()

		databaseErr := errors.New("database unavailable")

		mock.ExpectExec(regexp.QuoteMeta(
			"UPDATE public.kyc_uploads",
		)).
			WithArgs(
				uint(7),
				"users",
				uint(42),
				objectKey,
				"version-123",
			).
			WillReturnError(databaseErr)

		err = NewSQLRepository(db).MarkConsumed(
			context.Background(),
			7,
			"users",
			42,
			objectKey,
			"version-123",
		)

		if !errors.Is(err, databaseErr) {
			t.Fatalf("expected database error, got %v", err)
		}

		if err := mock.ExpectationsWereMet(); err != nil {
			t.Fatal(err)
		}
	})
}
