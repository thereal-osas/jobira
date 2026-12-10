package kycstorage

import (
	"context"
	"errors"
	"regexp"
	"testing"
	"time"

	"github.com/DATA-DOG/go-sqlmock"
)

func TestSQLRepositoryCreatePending(t *testing.T) {
	now := time.Now().UTC()

	validRecord := func() *UploadRecord {
		return &UploadRecord{
			OwnerType:   "users",
			OwnerID:     42,
			RequestedBy: 42,
			ObjectKey:   "kyc/users/42/0123456789abcdef0123456789abcdef.pdf",
			ContentType: "application/pdf",
			SizeBytes:   1024,
			Status:      UploadStatusPending,
			ExpiresAt:   now.Add(5 * time.Minute),
		}
	}

	t.Run("creates pending user upload", func(t *testing.T) {
		db, mock, err := sqlmock.New()
		if err != nil {
			t.Fatal(err)
		}
		defer db.Close()

		record := validRecord()

		mock.ExpectQuery(regexp.QuoteMeta(
			"INSERT INTO public.kyc_uploads",
		)).
			WithArgs(
				"users",
				uint(42),
				uint(42),
				nil,
				uint(42),
				record.ObjectKey,
				"application/pdf",
				int64(1024),
				UploadStatusPending,
				record.ExpiresAt,
			).
			WillReturnRows(
				sqlmock.NewRows([]string{"id", "created_at"}).
					AddRow(7, now),
			)

		repo := NewSQLRepository(db)

		if err := repo.CreatePending(context.Background(), record); err != nil {
			t.Fatalf("CreatePending: %v", err)
		}

		if record.ID != 7 {
			t.Fatalf("ID = %d, want 7", record.ID)
		}

		if !record.CreatedAt.Equal(now) {
			t.Fatalf("CreatedAt = %v, want %v", record.CreatedAt, now)
		}

		if err := mock.ExpectationsWereMet(); err != nil {
			t.Fatal(err)
		}
	})

	t.Run("rejects requester mismatch", func(t *testing.T) {
		db, mock, err := sqlmock.New()
		if err != nil {
			t.Fatal(err)
		}
		defer db.Close()

		record := validRecord()
		record.RequestedBy = 99

		err = NewSQLRepository(db).CreatePending(
			context.Background(),
			record,
		)

		if !errors.Is(err, ErrInvalidUploadRecord) {
			t.Fatalf("expected ErrInvalidUploadRecord, got %v", err)
		}

		if err := mock.ExpectationsWereMet(); err != nil {
			t.Fatal(err)
		}
	})

	t.Run("rejects expired upload", func(t *testing.T) {
		db, mock, err := sqlmock.New()
		if err != nil {
			t.Fatal(err)
		}
		defer db.Close()

		record := validRecord()
		record.ExpiresAt = now.Add(-time.Minute)

		err = NewSQLRepository(db).CreatePending(
			context.Background(),
			record,
		)

		if !errors.Is(err, ErrInvalidUploadRecord) {
			t.Fatalf("expected ErrInvalidUploadRecord, got %v", err)
		}

		if err := mock.ExpectationsWereMet(); err != nil {
			t.Fatal(err)
		}
	})
}

func TestSQLRepositoryCreatePendingCompany(t *testing.T) {
	now := time.Now().UTC()

	newRecord := func() *UploadRecord {
		return &UploadRecord{
			OwnerType:   "companies",
			OwnerID:     12,
			RequestedBy: 42,
			ObjectKey:   "kyc/companies/12/0123456789abcdef0123456789abcdef.pdf",
			ContentType: "application/pdf",
			SizeBytes:   2048,
			Status:      UploadStatusPending,
			ExpiresAt:   now.Add(5 * time.Minute),
		}
	}

	t.Run("creates company upload with separate requester", func(t *testing.T) {
		db, mock, err := sqlmock.New()
		if err != nil {
			t.Fatal(err)
		}
		defer db.Close()

		record := newRecord()

		mock.ExpectQuery(regexp.QuoteMeta(
			"INSERT INTO public.kyc_uploads",
		)).
			WithArgs(
				"companies",
				uint(12),
				nil,
				uint(12),
				uint(42),
				record.ObjectKey,
				"application/pdf",
				int64(2048),
				UploadStatusPending,
				record.ExpiresAt,
			).
			WillReturnRows(
				sqlmock.NewRows([]string{"id", "created_at"}).
					AddRow(15, now),
			)

		err = NewSQLRepository(db).CreatePending(
			context.Background(),
			record,
		)
		if err != nil {
			t.Fatalf("CreatePending: %v", err)
		}

		if record.ID != 15 {
			t.Fatalf("ID = %d, want 15", record.ID)
		}

		if err := mock.ExpectationsWereMet(); err != nil {
			t.Fatal(err)
		}
	})

	t.Run("rejects missing company requester", func(t *testing.T) {
		db, mock, err := sqlmock.New()
		if err != nil {
			t.Fatal(err)
		}
		defer db.Close()

		record := newRecord()
		record.RequestedBy = 0

		err = NewSQLRepository(db).CreatePending(
			context.Background(),
			record,
		)

		if !errors.Is(err, ErrInvalidUploadRecord) {
			t.Fatalf("expected ErrInvalidUploadRecord, got %v", err)
		}

		if err := mock.ExpectationsWereMet(); err != nil {
			t.Fatal(err)
		}
	})
}
