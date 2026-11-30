package kycstorage

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/DATA-DOG/go-sqlmock"
)

func TestGetVerifiedUpload_Success(t *testing.T) {
	db, mock, err := sqlmock.New()
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()

	now := time.Now()
	created := now.Add(-time.Minute)
	expires := now.Add(time.Hour)

	mock.ExpectQuery("SELECT").
		WithArgs(uint(55), "users", uint(12), uint(12)).
		WillReturnRows(
			sqlmock.NewRows([]string{
				"id", "owner_type", "owner_id", "requested_by",
				"object_key", "content_type", "size_bytes",
				"version_id", "status", "expires_at", "created_at",
			}).AddRow(
				55, "users", 12, 12,
				"kyc/users/12/abcdef0123456789abcdef0123456789.pdf",
				"application/pdf", 1024,
				"version-1", "verified", expires, created,
			),
		)

	repo := NewSQLRepository(db)
	record, err := repo.GetVerifiedUpload(
		context.Background(), 55, "users", 12, 12,
	)
	if err != nil {
		t.Fatalf("expected verified upload, got %v", err)
	}
	if record.ID != 55 ||
		record.OwnerID != 12 ||
		record.Status != UploadStatusVerified ||
		record.VersionID != "version-1" {
		t.Fatalf("unexpected record: %+v", record)
	}

	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatal(err)
	}
}

func TestGetVerifiedUpload_RejectUnavailable(t *testing.T) {
	tests := []struct {
		name        string
		ownerType   string
		ownerID     uint
		requestedBy uint
	}{
		{"OtherUser", "users", 12, 99},
		{"Expired", "users", 12, 12},
		{"Consumed", "users", 12, 12},
		{"OtherCompany", "companies", 20, 99},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			db, mock, err := sqlmock.New()
			if err != nil {
				t.Fatal(err)
			}
			defer db.Close()

			mock.ExpectQuery("SELECT").
				WithArgs(uint(55), tt.ownerType, tt.ownerID, tt.requestedBy).
				WillReturnRows(
					sqlmock.NewRows([]string{
						"id", "owner_type", "owner_id", "requested_by",
						"object_key", "content_type", "size_bytes",
						"version_id", "status", "expires_at", "created_at",
					}),
				)

			repo := NewSQLRepository(db)
			record, err := repo.GetVerifiedUpload(
				context.Background(),
				55,
				tt.ownerType,
				tt.ownerID,
				tt.requestedBy,
			)

			if !errors.Is(err, ErrVerifiedUploadNotFound) {
				t.Fatalf("expected ErrVerifiedUploadNotFound, got %v", err)
			}
			if record != nil {
				t.Fatal("unavailable upload must not be returned")
			}
			if err := mock.ExpectationsWereMet(); err != nil {
				t.Fatal(err)
			}
		})
	}
}
