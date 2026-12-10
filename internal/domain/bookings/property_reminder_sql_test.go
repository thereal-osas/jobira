package bookings

import (
	"context"
	"regexp"
	"testing"
	"time"

	"github.com/DATA-DOG/go-sqlmock"
)

func TestSQLRepository_ListUpcomingForReminders_PropertyRetrieval(t *testing.T) {
	repo, mock, _ := newRepositoryMock(t)

	ctx := context.Background()

	now := time.Now().UTC().Truncate(time.Second)
	horizon := now.Add(24 * time.Hour)

	firstStart := now.Add(2 * time.Hour)
	firstEnd := firstStart.Add(time.Hour)

	secondStart := now.Add(4 * time.Hour)
	secondEnd := secondStart.Add(time.Hour)

	thirdStart := now.Add(6 * time.Hour)
	thirdEnd := thirdStart.Add(time.Hour)

	rows := sqlmock.NewRows([]string{
		"id",
		"job_id",
		"property_id",
		"application_id",
		"client_id",
		"cleaner_id",
		"status",
		"scheduled_at",
		"scheduled_end_at",
		"reminder_24h_sent_at",
		"reminder_2h_sent_at",
	}).
		AddRow(
			1,
			10,
			40,
			11,
			20,
			30,
			"confirmed",
			firstStart,
			firstEnd,
			nil,
			nil,
		).
		AddRow(
			2,
			12,
			nil,
			nil,
			21,
			31,
			"confirmed",
			secondStart,
			secondEnd,
			now,
			nil,
		).
		AddRow(
			3,
			13,
			50,
			14,
			22,
			32,
			"confirmed",
			thirdStart,
			thirdEnd,
			nil,
			nil,
		)

	mock.ExpectQuery(regexp.QuoteMeta(`
        SELECT
            id,
            job_id,
            property_id,
            application_id,
            client_id,
            cleaner_id,
            status,
            scheduled_at,
            scheduled_end_at,
            reminder_24h_sent_at,
            reminder_2h_sent_at
        FROM bookings
        WHERE status = 'confirmed'
          AND scheduled_at IS NOT NULL
          AND scheduled_at > $1
          AND scheduled_at <= $2
          AND (
                reminder_24h_sent_at IS NULL
                OR reminder_2h_sent_at IS NULL
          )
        ORDER BY scheduled_at ASC
    `)).
		WithArgs(now, horizon).
		WillReturnRows(rows)

	bookings, err := repo.ListUpcomingForReminders(
		ctx,
		now,
		horizon,
	)

	if err != nil {
		t.Fatalf("unexpected reminder retrieval error: %v", err)
	}

	if len(bookings) != 3 {
		t.Fatalf("expected 3 bookings, got %d", len(bookings))
	}

	if bookings[0].PropertyID == nil ||
		*bookings[0].PropertyID != 40 {
		t.Fatal("expected first booking property id 40")
	}

	if bookings[1].PropertyID != nil {
		t.Fatal("expected legacy booking property id to be nil")
	}

	if bookings[2].PropertyID == nil ||
		*bookings[2].PropertyID != 50 {
		t.Fatal("expected third booking property id 50")
	}

	if bookings[0].PropertyID == bookings[2].PropertyID {
		t.Fatal("property pointers must be independent")
	}

	if bookings[0].ApplicationID == nil ||
		*bookings[0].ApplicationID != 11 {
		t.Fatal("application ID mapping changed")
	}

	if bookings[1].ApplicationID != nil {
		t.Fatal("legacy application ID should remain nil")
	}

	if bookings[2].ApplicationID == nil ||
		*bookings[2].ApplicationID != 14 {
		t.Fatal("third application ID mapping changed")
	}

	if bookings[0].Reminder24hSentAt != nil {
		t.Fatal("first booking reminder should remain unsent")
	}

	if bookings[1].Reminder24hSentAt == nil ||
		!bookings[1].Reminder24hSentAt.Equal(now) {
		t.Fatal("existing reminder timestamp was not preserved")
	}

	expectedStarts := []time.Time{
		firstStart,
		secondStart,
		thirdStart,
	}

	expectedEnds := []time.Time{
		firstEnd,
		secondEnd,
		thirdEnd,
	}

	for i, booking := range bookings {
		if booking.Status != "confirmed" {
			t.Fatalf("booking %d has incorrect status", i)
		}

		if booking.ScheduledAt == nil ||
			!booking.ScheduledAt.Equal(expectedStarts[i]) {
			t.Fatalf("booking %d has incorrect start time", i)
		}

		if booking.ScheduledEndAt == nil ||
			!booking.ScheduledEndAt.Equal(expectedEnds[i]) {
			t.Fatalf("booking %d has incorrect end time", i)
		}

		if booking.Reminder2hSentAt != nil {
			t.Fatalf("booking %d has unexpected reminder timestamp", i)
		}
	}

	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatal(err)
	}
}
