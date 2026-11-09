package adminmoderation

import (
	"context"
	"errors"
	"regexp"
	"testing"
	"time"

	"github.com/DATA-DOG/go-sqlmock"
)

const listNoShowReviewsQuery = `
        SELECT
            cleaner_id,
            COUNT(*) AS confirmed_no_shows,
            MAX(no_show_reviewed_at) AS last_confirmed_at
        FROM bookings
        WHERE no_show_status = 'confirmed'
          AND no_show_reviewed_at >= $1
        GROUP BY cleaner_id
        HAVING COUNT(*) >= 3
        ORDER BY confirmed_no_shows DESC, last_confirmed_at DESC
    `

func TestSQLRepository_ListNoShowReviews_Success(t *testing.T) {
	db, mock, err := sqlmock.New()
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()

	repo := NewSQLRepository(db)
	now := time.Now().UTC()
	since := now.AddDate(0, -6, 0)

	rows := sqlmock.NewRows([]string{
		"cleaner_id",
		"confirmed_no_shows",
		"last_confirmed_at",
	}).
		AddRow(12, 5, now).
		AddRow(18, 3, now.Add(-24*time.Hour))

	mock.ExpectQuery(regexp.QuoteMeta(listNoShowReviewsQuery)).
		WithArgs(since).
		WillReturnRows(rows)

	reviews, err := repo.ListNoShowReviews(
		context.Background(),
		since,
	)
	if err != nil {
		t.Fatal(err)
	}

	if len(reviews) != 2 {
		t.Fatalf("expected 2 reviews, got %d", len(reviews))
	}

	if reviews[0].CleanerID != 12 ||
		reviews[0].ConfirmedNoShows != 5 ||
		!reviews[0].LastConfirmedAt.Equal(now) {
		t.Fatalf("unexpected first review: %+v", reviews[0])
	}

	if reviews[1].CleanerID != 18 ||
		reviews[1].ConfirmedNoShows != 3 {
		t.Fatalf("unexpected second review: %+v", reviews[1])
	}

	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatal(err)
	}
}

func TestSQLRepository_ListNoShowReviews_Empty(t *testing.T) {
	db, mock, err := sqlmock.New()
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()

	repo := NewSQLRepository(db)
	since := time.Now().UTC().AddDate(0, -6, 0)

	mock.ExpectQuery(regexp.QuoteMeta(listNoShowReviewsQuery)).
		WithArgs(since).
		WillReturnRows(sqlmock.NewRows([]string{
			"cleaner_id",
			"confirmed_no_shows",
			"last_confirmed_at",
		}))

	reviews, err := repo.ListNoShowReviews(
		context.Background(),
		since,
	)
	if err != nil {
		t.Fatal(err)
	}

	if len(reviews) != 0 {
		t.Fatalf("expected empty reviews, got %d", len(reviews))
	}

	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatal(err)
	}
}

func TestSQLRepository_ListNoShowReviews_QueryError(t *testing.T) {
	db, mock, err := sqlmock.New()
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()

	repo := NewSQLRepository(db)
	since := time.Now().UTC().AddDate(0, -6, 0)
	expectedErr := errors.New("database unavailable")

	mock.ExpectQuery(regexp.QuoteMeta(listNoShowReviewsQuery)).
		WithArgs(since).
		WillReturnError(expectedErr)

	reviews, err := repo.ListNoShowReviews(
		context.Background(),
		since,
	)

	if !errors.Is(err, expectedErr) {
		t.Fatalf("expected database error, got %v", err)
	}

	if reviews != nil {
		t.Fatalf("expected nil reviews, got %+v", reviews)
	}

	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatal(err)
	}
}

func TestSQLRepository_ListNoShowReviews_ScanError(t *testing.T) {
	db, mock, err := sqlmock.New()
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()

	repo := NewSQLRepository(db)
	since := time.Now().UTC().AddDate(0, -6, 0)

	mock.ExpectQuery(regexp.QuoteMeta(listNoShowReviewsQuery)).
		WithArgs(since).
		WillReturnRows(
			sqlmock.NewRows([]string{
				"cleaner_id",
				"confirmed_no_shows",
				"last_confirmed_at",
			}).AddRow("invalid-id", 3, time.Now()),
		)

	_, err = repo.ListNoShowReviews(
		context.Background(),
		since,
	)
	if err == nil {
		t.Fatal("expected scan error")
	}

	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatal(err)
	}
}
