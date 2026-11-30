package jobpulse

import (
	"context"
	"os"
	"regexp"
	"strings"
	"testing"
	"time"

	"github.com/DATA-DOG/go-sqlmock"
)

func TestSQLRepository_GetSnapshot_ExcludesWithdrawnApplications(t *testing.T) {
	db, mock, err := sqlmock.New()
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()

	repo := NewSQLRepository(db)

	query := regexp.MustCompile(`(?is)LEFT\s+JOIN\s+applications\s+a\s+ON\s+a\.job_id\s*=\s*j\.id\s+AND\s+a\.status\s*<>\s*'withdrawn'`)

	mock.ExpectQuery(query.String()).
		WithArgs(uint(10), sqlmock.AnyArg()).
		WillReturnRows(sqlmock.NewRows([]string{
			"id", "status", "created_at",
			"application_count", "recent_application_count",
			"booking_count",
		}).AddRow(10, "open", time.Now().UTC(), 2, 1, 0))

	result, err := repo.GetSnapshot(context.Background(), 10)
	if err != nil {
		t.Fatal(err)
	}

	if result.ApplicationCount != 2 || result.RecentApplicationCount != 1 {
		t.Fatalf("unexpected application counts: %+v", result)
	}

	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatal(err)
	}
}

func TestSQLRepository_GetSnapshot_OnlyCountsConfirmedBookingLifecycle(t *testing.T) {
	db, mock, err := sqlmock.New()
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()

	repo := NewSQLRepository(db)

	query := regexp.MustCompile(`(?is)LEFT\s+JOIN\s+bookings\s+b\s+ON\s+b\.job_id\s*=\s*j\.id\s+AND\s+b\.status\s+IN\s*\(([^)]*)\)`)

	mock.ExpectQuery(query.String()).
		WithArgs(uint(10), sqlmock.AnyArg()).
		WillReturnRows(sqlmock.NewRows([]string{
			"id", "status", "created_at",
			"application_count", "recent_application_count",
			"booking_count",
		}).AddRow(10, "open", time.Now().UTC(), 2, 1, 1))

	result, err := repo.GetSnapshot(context.Background(), 10)
	if err != nil {
		t.Fatal(err)
	}

	if result.BookingCount != 1 {
		t.Fatalf("expected one qualifying booking, got %d", result.BookingCount)
	}

	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatal(err)
	}

	sqlSource := readJobPulseRepositorySource(t)
	for _, status := range []string{
		"'confirmed'", "'in_progress'", "'completed'", "'closed'",
	} {
		if !strings.Contains(sqlSource, status) {
			t.Fatalf("missing qualifying booking status %s", status)
		}
	}
}

func readJobPulseRepositorySource(t *testing.T) string {
	t.Helper()
	source, err := os.ReadFile("repository_sql.go")
	if err != nil {
		t.Fatal(err)
	}
	return string(source)
}
