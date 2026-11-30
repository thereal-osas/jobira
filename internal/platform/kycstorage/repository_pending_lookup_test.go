package kycstorage

import (
	"context"
	"errors"
	"regexp"
	"testing"
	"time"

	"github.com/DATA-DOG/go-sqlmock"
)

func TestGetPendingUpload_Success(t *testing.T) {
	db, mock, err := sqlmock.New()
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()

	repo := NewSQLRepository(db)

	now := time.Now().UTC()
	createdAt := now.Add(-time.Minute)
	expiresAt := now.Add(4 * time.Minute)

	objectKey := "kyc/users/12/0123456789abcdef0123456789abcdef.pdf"

	rows := sqlmock.NewRows([]string{
		"id", "owner_type", "owner_id", "requested_by",
		"object_key", "content_type", "size_bytes",
		"version_id", "status", "expires_at", "created_at",
	}).AddRow(
		7, "users", 12, 12,
		objectKey, "application/pdf", 2048,
		nil, UploadStatusPending, expiresAt, createdAt,
	)

	mock.ExpectQuery(regexp.QuoteMeta("FROM public.kyc_uploads")).
		WithArgs(uint(7), "users", uint(12), uint(12)).
		WillReturnRows(rows)

	record, err := repo.GetPendingUpload(
		context.Background(), 7, "users", 12, 12,
	)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	if record.ID != 7 ||
		record.OwnerID != 12 ||
		record.RequestedBy != 12 ||
		record.Status != UploadStatusPending ||
		record.ObjectKey != objectKey {
		t.Fatalf("unexpected pending upload: %+v", record)
	}

	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatal(err)
	}
}

func TestGetPendingUpload_RejectWrongOwnerOrUploader(t *testing.T) {
	tests := []struct {
		name        string
		ownerType   string
		ownerID     uint
		requestedBy uint
	}{
		{
			name:        "wrong personal owner",
			ownerType:   "users",
			ownerID:     99,
			requestedBy: 99,
		},
		{
			name:        "wrong company",
			ownerType:   "companies",
			ownerID:     99,
			requestedBy: 12,
		},
		{
			name:        "wrong company uploader",
			ownerType:   "companies",
			ownerID:     20,
			requestedBy: 99,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			db, mock, err := sqlmock.New()
			if err != nil {
				t.Fatal(err)
			}
			defer db.Close()

			repo := NewSQLRepository(db)

			mock.ExpectQuery(regexp.QuoteMeta("FROM public.kyc_uploads")).
				WithArgs(
					uint(7),
					tt.ownerType,
					tt.ownerID,
					tt.requestedBy,
				).
				WillReturnRows(
					sqlmock.NewRows([]string{
						"id", "owner_type", "owner_id",
						"requested_by", "object_key",
						"content_type", "size_bytes",
						"version_id", "status",
						"expires_at", "created_at",
					}),
				)

			_, err = repo.GetPendingUpload(
				context.Background(),
				7,
				tt.ownerType,
				tt.ownerID,
				tt.requestedBy,
			)

			if !errors.Is(err, ErrPendingUploadNotFound) {
				t.Fatalf(
					"expected ErrPendingUploadNotFound, got %v",
					err,
				)
			}

			if err := mock.ExpectationsWereMet(); err != nil {
				t.Fatal(err)
			}
		})
	}
}
