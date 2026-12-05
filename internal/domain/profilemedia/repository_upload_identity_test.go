package profilemedia

import (
	"context"
	"database/sql"
	"errors"
	"regexp"
	"testing"
	"time"

	"github.com/DATA-DOG/go-sqlmock"
)

func TestSQLRepository_GetBySourceUploadKey_Success(t *testing.T) {
	db, mock, err := sqlmock.New()
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()

	repo := NewSQLRepository(db)

	key := "pending/users/42/abcdef1234567890abcdef1234567890.jpg"
	now := time.Now()

	mock.ExpectQuery(regexp.QuoteMeta(
		"FROM profile_media WHERE NOT EXISTS ( SELECT 1 FROM passport_portfolio_media ppm WHERE ppm.media_id = profile_media.id ) AND source_upload_key = $1",
	)).
		WithArgs(key).
		WillReturnRows(
			sqlmock.NewRows([]string{
				"id", "owner_user_id", "company_id",
				"media_type", "url", "storage_key",
				"source_upload_key", "caption",
				"sort_order", "created_at", "updated_at",
			}).AddRow(
				7, 42, nil, "portfolio", "",
				"media/users/42/photo.jpg",
				key, "Kitchen", 0, now, now,
			),
		)

	media, err := repo.GetBySourceUploadKey(context.Background(), key)
	if err != nil {
		t.Fatal(err)
	}

	if media.ID != 7 ||
		media.OwnerUserID == nil ||
		*media.OwnerUserID != 42 ||
		media.SourceUploadKey != key {
		t.Fatalf("unexpected media: %+v", media)
	}

	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatal(err)
	}
}

func TestSQLRepository_GetBySourceUploadKey_NotFound(t *testing.T) {
	db, mock, err := sqlmock.New()
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()

	repo := NewSQLRepository(db)

	key := "pending/users/42/missing.jpg"

	mock.ExpectQuery(regexp.QuoteMeta(
		"FROM profile_media WHERE NOT EXISTS ( SELECT 1 FROM passport_portfolio_media ppm WHERE ppm.media_id = profile_media.id ) AND source_upload_key = $1",
	)).
		WithArgs(key).
		WillReturnError(sql.ErrNoRows)

	_, err = repo.GetBySourceUploadKey(context.Background(), key)
	if !errors.Is(err, ErrMediaNotFound) {
		t.Fatalf("expected ErrMediaNotFound, got %v", err)
	}

	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatal(err)
	}
}
