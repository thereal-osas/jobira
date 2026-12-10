package jobalerts

import (
	"context"
	"errors"
	"regexp"
	"testing"
	"time"

	"github.com/DATA-DOG/go-sqlmock"
)

func TestListActiveForMatching(t *testing.T) {
	db, mock, err := sqlmock.New()
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()

	repo := NewSQLRepository(db)
	now := time.Now()

	mock.ExpectQuery(
		"(?s)" +
			regexp.QuoteMeta("FROM job_alerts a") +
			".*" +
			regexp.QuoteMeta("u.account_status = 'active'") +
			".*" +
			regexp.QuoteMeta("FROM cleaner_profiles cp") +
			".*" +
			regexp.QuoteMeta("FROM company_members cm") +
			".*" +
			regexp.QuoteMeta("cm.status = 'active'") +
			".*" +
			regexp.QuoteMeta("cm.role = 'cleaner'"),
	).WillReturnRows(
		sqlmock.NewRows([]string{
			"id",
			"user_id",
			"location",
			"job_type",
			"minimum_budget",
			"is_active",
			"created_at",
			"updated_at",
		}).AddRow(
			1, 10, "London", "domestic", 50, true, now, now,
		),
	)

	alerts, err := repo.ListActiveForMatching(context.Background())
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	if len(alerts) != 1 || alerts[0].UserID != 10 {
		t.Fatalf("unexpected alerts: %+v", alerts)
	}

	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatal(err)
	}
}

func TestListActiveForMatching_QueryError(t *testing.T) {
	db, mock, err := sqlmock.New()
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()

	repo := NewSQLRepository(db)

	mock.ExpectQuery("(?s)FROM job_alerts a").
		WillReturnError(errors.New("database unavailable"))

	_, err = repo.ListActiveForMatching(context.Background())
	if err == nil {
		t.Fatal("expected query error")
	}

	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatal(err)
	}
}
