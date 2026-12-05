package profilemedia

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/DATA-DOG/go-sqlmock"
)

func moderatedMediaTestRows() *sqlmock.Rows {
	now := time.Now()

	return sqlmock.NewRows([]string{
		"id",
		"owner_user_id",
		"company_id",
		"media_type",
		"url",
		"caption",
		"sort_order",
		"moderation_status",
		"moderation_provider",
		"moderation_reason",
		"moderation_score",
		"moderated_at",
		"moderated_by",
		"moderation_attempts",
		"created_at",
		"updated_at",
		"storage_key",
	}).AddRow(
		10,
		5,
		nil,
		MediaTypePortfolio,
		"https://example.com/work.jpg",
		"Kitchen cleaning",
		0,
		"approved",
		"aws-rekognition",
		"safe image",
		99.5,
		now,
		nil,
		1,
		now,
		now,
		"media/users/5/test-photo.jpg",
	)
}

func TestSQLRepository_GetByIDWithModeration(t *testing.T) {
	repo, mock := newModerationTestRepository(t)

	mock.ExpectQuery(
		`(?s)SELECT.*moderation_status.*FROM profile_media.*WHERE NOT EXISTS \( SELECT 1 FROM passport_portfolio_media ppm WHERE ppm\.media_id = profile_media\.id \) AND id = \$1`,
	).
		WithArgs(uint(10)).
		WillReturnRows(moderatedMediaTestRows())

	media, err := repo.GetByIDWithModeration(
		context.Background(),
		10,
	)
	if err != nil {
		t.Fatalf("get moderated media: %v", err)
	}

	if media.ModerationStatus != ModerationApproved {
		t.Fatalf(
			"expected approved, got %s",
			media.ModerationStatus,
		)
	}

	if media.ModerationScore == nil ||
		*media.ModerationScore != 99.5 {
		t.Fatal("expected moderation score 99.5")
	}
}

func TestSQLRepository_GetByIDWithModeration_NotFound(
	t *testing.T,
) {
	repo, mock := newModerationTestRepository(t)

	mock.ExpectQuery("FROM profile_media").
		WithArgs(uint(404)).
		WillReturnRows(sqlmock.NewRows([]string{
			"id",
		}))

	_, err := repo.GetByIDWithModeration(
		context.Background(),
		404,
	)

	if !errors.Is(err, ErrMediaNotFound) {
		t.Fatalf(
			"expected ErrMediaNotFound, got %v",
			err,
		)
	}
}

func TestSQLRepository_ListApprovedByUserID(t *testing.T) {
	repo, mock := newModerationTestRepository(t)

	mock.ExpectQuery(
		"FROM profile_media(.|\\s)*moderation_status = 'approved'",
	).
		WithArgs(uint(5)).
		WillReturnRows(moderatedMediaTestRows())

	items, err := repo.ListApprovedByUserID(
		context.Background(),
		5,
	)
	if err != nil {
		t.Fatalf("list approved user media: %v", err)
	}

	if len(items) != 1 {
		t.Fatalf("expected 1 approved image, got %d", len(items))
	}

	if items[0].ModerationStatus != ModerationApproved {
		t.Fatal("public image must be approved")
	}
}

func TestSQLRepository_ListApprovedByCompanyID(t *testing.T) {
	repo, mock := newModerationTestRepository(t)

	mock.ExpectQuery(
		"FROM profile_media(.|\\s)*moderation_status = 'approved'",
	).
		WithArgs(uint(7)).
		WillReturnRows(sqlmock.NewRows([]string{
			"id",
			"owner_user_id",
			"company_id",
			"media_type",
			"url",
			"caption",
			"sort_order",
			"moderation_status",
			"moderation_provider",
			"moderation_reason",
			"moderation_score",
			"moderated_at",
			"moderated_by",
			"moderation_attempts",
			"created_at",
			"updated_at",
			"storage_key",
		}).AddRow(
			20,
			nil,
			7,
			MediaTypeCompanyLogo,
			"https://example.com/logo.jpg",
			"",
			0,
			"approved",
			"admin",
			"",
			nil,
			nil,
			99,
			1,
			time.Now(),
			time.Now(),
			"media/users/15/test-photo.jpg",
		))

	items, err := repo.ListApprovedByCompanyID(
		context.Background(),
		7,
	)
	if err != nil {
		t.Fatalf("list approved company media: %v", err)
	}

	if len(items) != 1 {
		t.Fatalf("expected 1 approved company image, got %d", len(items))
	}

	if items[0].CompanyID == nil || *items[0].CompanyID != 7 {
		t.Fatal("expected company ID 7")
	}
}

func TestSQLRepository_ListAllByUserID(t *testing.T) {
	repo, mock := newModerationTestRepository(t)

	now := time.Now()

	rows := sqlmock.NewRows([]string{
		"id",
		"owner_user_id",
		"company_id",
		"media_type",
		"url",
		"caption",
		"sort_order",
		"moderation_status",
		"moderation_provider",
		"moderation_reason",
		"moderation_score",
		"moderated_at",
		"moderated_by",
		"moderation_attempts",
		"created_at",
		"updated_at",
		"storage_key",
	}).AddRow(
		11,
		5,
		nil,
		MediaTypePortfolio,
		"https://example.com/pending.jpg",
		"",
		0,
		"pending",
		"",
		"",
		nil,
		nil,
		nil,
		0,
		now,
		now,
		"media/users/15/test-photo.jpg",
	)

	mock.ExpectQuery("FROM profile_media").
		WithArgs(uint(5)).
		WillReturnRows(rows)

	items, err := repo.ListAllByUserID(
		context.Background(),
		5,
	)
	if err != nil {
		t.Fatalf("list owner media: %v", err)
	}

	if len(items) != 1 {
		t.Fatalf("expected 1 item, got %d", len(items))
	}

	if items[0].ModerationStatus != ModerationPending {
		t.Fatal("owner should see pending moderation status")
	}
}

func TestSQLRepository_CountPortfolioPhotos_ApprovedOnly(
	t *testing.T,
) {
	repo, mock := newModerationTestRepository(t)

	mock.ExpectQuery(
		"SELECT COUNT\\(\\*\\)(.|\\s)*moderation_status = 'approved'",
	).
		WithArgs(uint(5), MediaTypePortfolio).
		WillReturnRows(
			sqlmock.NewRows([]string{"count"}).AddRow(3),
		)

	count, err := repo.CountPortfolioPhotos(
		context.Background(),
		5,
	)
	if err != nil {
		t.Fatalf("count approved portfolio photos: %v", err)
	}

	if count != 3 {
		t.Fatalf("expected 3 approved photos, got %d", count)
	}
}
