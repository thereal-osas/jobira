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

const finalizeTestKey = "pending/users/42/abcdef1234567890abcdef1234567890.jpg"

func newFinalizeTestMedia() *ProfileMedia {
	ownerID := uint(42)

	return &ProfileMedia{
		OwnerUserID:     &ownerID,
		MediaType:       MediaTypePortfolio,
		URL:             "",
		StorageKey:      "media/users/42/photo.jpg",
		SourceUploadKey: finalizeTestKey,
		Caption:         "Kitchen",
		SortOrder:       0,
	}
}

func expectFinalizeLock(mock sqlmock.Sqlmock) {
	mock.ExpectExec(regexp.QuoteMeta(
		"SELECT pg_advisory_xact_lock(hashtext($1), hashtext($2))",
	)).
		WithArgs("users", "42").
		WillReturnResult(sqlmock.NewResult(0, 1))
}

func expectNoExistingUpload(mock sqlmock.Sqlmock) {
	mock.ExpectQuery(regexp.QuoteMeta(
		"SELECT id FROM profile_media WHERE NOT EXISTS ( SELECT 1 FROM passport_portfolio_media ppm WHERE ppm.media_id = profile_media.id ) AND source_upload_key = $1",
	)).
		WithArgs(finalizeTestKey).
		WillReturnError(sql.ErrNoRows)
}

func TestRegisterFinalizedMedia_Success(t *testing.T) {
	db, mock, err := sqlmock.New()
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()

	repo := NewSQLRepository(db)
	media := newFinalizeTestMedia()
	now := time.Now()

	mock.ExpectBegin()

	expectFinalizeLock(mock)
	expectNoExistingUpload(mock)

	mock.ExpectQuery(regexp.QuoteMeta(
		"SELECT COUNT(*) FROM profile_media WHERE NOT EXISTS ( SELECT 1 FROM passport_portfolio_media ppm WHERE ppm.media_id = profile_media.id ) AND owner_user_id = $1 AND media_type = $2",
	)).
		WithArgs(uint(42), MediaTypePortfolio).
		WillReturnRows(
			sqlmock.NewRows([]string{"count"}).AddRow(2),
		)

	mock.ExpectQuery(regexp.QuoteMeta(
		"INSERT INTO profile_media",
	)).
		WithArgs(
			media.OwnerUserID,
			nil,
			media.MediaType,
			media.URL,
			media.StorageKey,
			media.SourceUploadKey,
			media.Caption,
			media.SortOrder,
		).
		WillReturnRows(
			sqlmock.NewRows([]string{
				"id", "created_at", "updated_at",
			}).AddRow(10, now, now),
		)

	mock.ExpectCommit()

	result, created, err := repo.RegisterFinalizedMedia(
		context.Background(),
		media,
	)

	if err != nil {
		t.Fatal(err)
	}
	if !created {
		t.Fatal("expected a newly created record")
	}
	if result.ID != 10 {
		t.Fatalf("expected media ID 10, got %d", result.ID)
	}

	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatal(err)
	}
}

func TestRegisterFinalizedMedia_LimitReached(t *testing.T) {
	db, mock, err := sqlmock.New()
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()

	repo := NewSQLRepository(db)

	mock.ExpectBegin()
	expectFinalizeLock(mock)
	expectNoExistingUpload(mock)

	mock.ExpectQuery(regexp.QuoteMeta(
		"SELECT COUNT(*) FROM profile_media WHERE NOT EXISTS ( SELECT 1 FROM passport_portfolio_media ppm WHERE ppm.media_id = profile_media.id ) AND owner_user_id = $1 AND media_type = $2",
	)).
		WithArgs(uint(42), MediaTypePortfolio).
		WillReturnRows(
			sqlmock.NewRows([]string{"count"}).AddRow(6),
		)

	mock.ExpectRollback()

	_, created, err := repo.RegisterFinalizedMedia(
		context.Background(),
		newFinalizeTestMedia(),
	)

	if !errors.Is(err, ErrPortfolioLimitReached) {
		t.Fatalf("expected portfolio limit error, got %v", err)
	}
	if created {
		t.Fatal("record should not have been created")
	}

	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatal(err)
	}
}

func TestRegisterFinalizedMedia_DatabaseFailure(t *testing.T) {
	db, mock, err := sqlmock.New()
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()

	repo := NewSQLRepository(db)
	dbErr := errors.New("database insert failed")

	mock.ExpectBegin()
	expectFinalizeLock(mock)
	expectNoExistingUpload(mock)

	mock.ExpectQuery(regexp.QuoteMeta(
		"SELECT COUNT(*) FROM profile_media WHERE NOT EXISTS ( SELECT 1 FROM passport_portfolio_media ppm WHERE ppm.media_id = profile_media.id ) AND owner_user_id = $1 AND media_type = $2",
	)).
		WithArgs(uint(42), MediaTypePortfolio).
		WillReturnRows(
			sqlmock.NewRows([]string{"count"}).AddRow(0),
		)

	mock.ExpectQuery(regexp.QuoteMeta(
		"INSERT INTO profile_media",
	)).
		WithArgs(
			sqlmock.AnyArg(),
			nil,
			MediaTypePortfolio,
			"",
			"media/users/42/photo.jpg",
			finalizeTestKey,
			"Kitchen",
			0,
		).
		WillReturnError(dbErr)

	mock.ExpectRollback()

	_, created, err := repo.RegisterFinalizedMedia(
		context.Background(),
		newFinalizeTestMedia(),
	)

	if !errors.Is(err, dbErr) {
		t.Fatalf("expected database failure, got %v", err)
	}
	if created {
		t.Fatal("record should not have been created")
	}

	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatal(err)
	}
}

func TestRegisterFinalizedMedia_InvalidInput(t *testing.T) {
	db, _, err := sqlmock.New()
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()

	repo := NewSQLRepository(db)

	_, created, err := repo.RegisterFinalizedMedia(
		context.Background(),
		&ProfileMedia{},
	)

	if !errors.Is(err, ErrInvalidInput) {
		t.Fatalf("expected invalid input, got %v", err)
	}
	if created {
		t.Fatal("invalid media must not be created")
	}
}

func TestRegisterFinalizedMedia_DuplicateReturnsExisting(t *testing.T) {
	db, mock, err := sqlmock.New()
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()

	repo := NewSQLRepository(db)
	media := newFinalizeTestMedia()
	now := time.Now()

	mock.ExpectBegin()
	expectFinalizeLock(mock)

	mock.ExpectQuery(regexp.QuoteMeta(
		"SELECT id FROM profile_media WHERE NOT EXISTS ( SELECT 1 FROM passport_portfolio_media ppm WHERE ppm.media_id = profile_media.id ) AND source_upload_key = $1",
	)).
		WithArgs(finalizeTestKey).
		WillReturnRows(
			sqlmock.NewRows([]string{"id"}).AddRow(25),
		)

	mock.ExpectCommit()

	mock.ExpectQuery(regexp.QuoteMeta(
		"SELECT id, owner_user_id, company_id, media_type, url, storage_key, source_upload_key, caption, sort_order, created_at, updated_at FROM profile_media WHERE NOT EXISTS ( SELECT 1 FROM passport_portfolio_media ppm WHERE ppm.media_id = profile_media.id ) AND source_upload_key = $1",
	)).
		WithArgs(finalizeTestKey).
		WillReturnRows(
			sqlmock.NewRows([]string{
				"id",
				"owner_user_id",
				"company_id",
				"media_type",
				"url",
				"storage_key",
				"source_upload_key",
				"caption",
				"sort_order",
				"created_at",
				"updated_at",
			}).AddRow(
				25,
				42,
				nil,
				MediaTypePortfolio,
				"",
				"media/users/42/original.jpg",
				finalizeTestKey,
				"Kitchen",
				0,
				now,
				now,
			),
		)

	result, created, err := repo.RegisterFinalizedMedia(
		context.Background(),
		media,
	)
	if err != nil {
		t.Fatal(err)
	}
	if created {
		t.Fatal("duplicate must not create another record")
	}
	if result == nil || result.ID != 25 {
		t.Fatalf("expected existing media ID 25, got %+v", result)
	}
	if result.StorageKey != "media/users/42/original.jpg" {
		t.Fatalf("unexpected existing storage key: %s", result.StorageKey)
	}

	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatal(err)
	}
}

func TestRegisterFinalizedMedia_DuplicateDifferentUserForbidden(t *testing.T) {
	db, mock, err := sqlmock.New()
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()

	repo := NewSQLRepository(db)
	media := newFinalizeTestMedia()
	now := time.Now()

	mock.ExpectBegin()
	expectFinalizeLock(mock)

	mock.ExpectQuery(regexp.QuoteMeta(
		"SELECT id FROM profile_media WHERE NOT EXISTS ( SELECT 1 FROM passport_portfolio_media ppm WHERE ppm.media_id = profile_media.id ) AND source_upload_key = $1",
	)).
		WithArgs(finalizeTestKey).
		WillReturnRows(
			sqlmock.NewRows([]string{"id"}).AddRow(25),
		)

	mock.ExpectCommit()

	mock.ExpectQuery(regexp.QuoteMeta(
		"SELECT id, owner_user_id, company_id, media_type, url, storage_key, source_upload_key, caption, sort_order, created_at, updated_at FROM profile_media WHERE NOT EXISTS ( SELECT 1 FROM passport_portfolio_media ppm WHERE ppm.media_id = profile_media.id ) AND source_upload_key = $1",
	)).
		WithArgs(finalizeTestKey).
		WillReturnRows(
			sqlmock.NewRows([]string{
				"id", "owner_user_id", "company_id",
				"media_type", "url", "storage_key",
				"source_upload_key", "caption", "sort_order",
				"created_at", "updated_at",
			}).AddRow(
				25, 99, nil, MediaTypePortfolio, "",
				"media/users/99/original.jpg",
				finalizeTestKey, "Kitchen", 0, now, now,
			),
		)

	result, created, err := repo.RegisterFinalizedMedia(
		context.Background(),
		media,
	)

	if !errors.Is(err, Errforbidden) {
		t.Fatalf("expected Errforbidden, got %v", err)
	}
	if created || result != nil {
		t.Fatal("another user's upload must not be registered")
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatal(err)
	}
}

func TestRegisterFinalizedMedia_DuplicateDifferentCompanyForbidden(t *testing.T) {
	db, mock, err := sqlmock.New()
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()

	repo := NewSQLRepository(db)
	companyID := uint(42)
	now := time.Now()

	media := &ProfileMedia{
		CompanyID:       &companyID,
		MediaType:       MediaTypeCompanyLogo,
		StorageKey:      "media/companies/42/new.png",
		SourceUploadKey: "pending/companies/42/upload.png",
	}

	mock.ExpectBegin()

	mock.ExpectExec(regexp.QuoteMeta(
		"SELECT pg_advisory_xact_lock(hashtext($1), hashtext($2))",
	)).
		WithArgs("companies", "42").
		WillReturnResult(sqlmock.NewResult(0, 1))

	mock.ExpectQuery(regexp.QuoteMeta(
		"SELECT id FROM profile_media WHERE NOT EXISTS ( SELECT 1 FROM passport_portfolio_media ppm WHERE ppm.media_id = profile_media.id ) AND source_upload_key = $1",
	)).
		WithArgs(media.SourceUploadKey).
		WillReturnRows(
			sqlmock.NewRows([]string{"id"}).AddRow(30),
		)

	mock.ExpectCommit()

	mock.ExpectQuery(regexp.QuoteMeta(
		"SELECT id, owner_user_id, company_id, media_type, url, storage_key, source_upload_key, caption, sort_order, created_at, updated_at FROM profile_media WHERE NOT EXISTS ( SELECT 1 FROM passport_portfolio_media ppm WHERE ppm.media_id = profile_media.id ) AND source_upload_key = $1",
	)).
		WithArgs(media.SourceUploadKey).
		WillReturnRows(
			sqlmock.NewRows([]string{
				"id", "owner_user_id", "company_id",
				"media_type", "url", "storage_key",
				"source_upload_key", "caption", "sort_order",
				"created_at", "updated_at",
			}).AddRow(
				30, nil, 99, MediaTypeCompanyLogo, "",
				"media/companies/99/original.png",
				media.SourceUploadKey, "", 0, now, now,
			),
		)

	result, created, err := repo.RegisterFinalizedMedia(
		context.Background(),
		media,
	)

	if !errors.Is(err, Errforbidden) {
		t.Fatalf("expected Errforbidden, got %v", err)
	}
	if created || result != nil {
		t.Fatal("another company's upload must not be registered")
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatal(err)
	}
}
