package propertyprofiles

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/DATA-DOG/go-sqlmock"
)

func TestPropertyReadinessScheduleAcceptance(t *testing.T) {
	ctx := context.Background()
	now := time.Now().UTC()
	past := now.Add(-time.Hour)
	future := now.Add(time.Hour)

	authorizationPattern := `(?s)SELECT EXISTS.*FROM users.*id = \$1.*role = 'client'.*account_family = 'business_client'.*account_status = 'active'`

	scopePattern := `(?s)FROM bookings b.*JOIN property_profiles p ON p.id = b.property_id.*p.owner_user_id = \$1.*b.client_id = \$1.*b.hiring_company_id IS NULL.*p.company_id IS NULL.*p.is_active = TRUE.*rental_cleaning.*airbnb_cleaning.*commercial_cleaning`

	totalsPattern := `(?s)SELECT.*COUNT.*` + scopePattern

	schedulePattern := `(?s)SELECT.*b.id.*p.name.*` +
		scopePattern + `.*ORDER BY.*LIMIT \$3`

	totalColumns := []string{
		"pending", "upcoming", "overdue",
		"in_progress", "awaiting_completion", "missing_schedule",
	}

	scheduleColumns := []string{
		"booking_id", "property_id", "property_name",
		"property_purpose", "cleaner_id", "status",
		"scheduled_at", "client_confirmed_completion",
	}

	setup := func(t *testing.T) (*SQLRepository, sqlmock.Sqlmock) {
		t.Helper()

		db, mock, err := sqlmock.New()
		if err != nil {
			t.Fatal(err)
		}

		t.Cleanup(func() {
			if err := mock.ExpectationsWereMet(); err != nil {
				t.Error(err)
			}
			db.Close()
		})

		return NewSQLRepository(db), mock
	}

	authorize := func(mock sqlmock.Sqlmock) {
		mock.ExpectBegin()

		mock.ExpectQuery(authorizationPattern).
			WithArgs(1).
			WillReturnRows(
				sqlmock.NewRows([]string{"exists"}).
					AddRow(true),
			)

		mock.ExpectQuery("SELECT transaction_timestamp").
			WillReturnRows(
				sqlmock.NewRows([]string{"timestamp"}).
					AddRow(now),
			)
	}

	t.Run("01_invalid_owner", func(t *testing.T) {
		repo := NewSQLRepository(nil)

		_, err := repo.GetPropertyReadinessSchedule(ctx, 0)

		if !errors.Is(err, ErrInvalidInput) {
			t.Fatalf("Invalid owner accepted: %v", err)
		}
	})

	t.Run("02_pending_confirmation", func(t *testing.T) {
		entry := PropertyScheduledCleaning{
			Status:      "pending",
			ScheduledAt: &past,
		}

		if propertyScheduleAttention(entry, now) !=
			"awaiting_confirmation" {
			t.Fatal("Incorrect pending classification")
		}
	})

	t.Run("03_upcoming_and_boundary_schedule", func(t *testing.T) {
		for _, value := range []time.Time{now, future} {
			entry := PropertyScheduledCleaning{
				Status:      "confirmed",
				ScheduledAt: &value,
			}

			if propertyScheduleAttention(entry, now) !=
				"upcoming_cleaning" {
				t.Fatal("Incorrect upcoming classification")
			}
		}
	})

	t.Run("04_overdue_and_missing_schedule", func(t *testing.T) {
		entry := PropertyScheduledCleaning{
			Status:      "confirmed",
			ScheduledAt: &past,
		}

		if propertyScheduleAttention(entry, now) !=
			"overdue_cleaning" {
			t.Fatal("Overdue booking not identified")
		}

		entry.ScheduledAt = nil

		if propertyScheduleAttention(entry, now) !=
			"missing_schedule" {
			t.Fatal("Missing schedule not identified")
		}
	})

	t.Run("05_active_and_completed_work", func(t *testing.T) {
		entry := PropertyScheduledCleaning{
			Status:      "in_progress",
			ScheduledAt: &past,
		}

		if propertyScheduleAttention(entry, now) !=
			"cleaning_in_progress" {
			t.Fatal("Incorrect active cleaning status")
		}

		for _, status := range []string{"completed", "closed"} {
			entry.Status = status
			entry.ClientConfirmedCompletion = false

			if propertyScheduleAttention(entry, now) !=
				"awaiting_completion_confirmation" {
				t.Fatal("Outstanding completion not identified")
			}

			entry.ClientConfirmedCompletion = true

			if propertyScheduleAttention(entry, now) != "none" {
				t.Fatal("Confirmed completion incorrectly outstanding")
			}
		}

		entry.Status = "cancelled"

		if propertyScheduleAttention(entry, now) != "none" {
			t.Fatal("Cancelled booking incorrectly outstanding")
		}
	})

	t.Run("06_business_owner_authorization", func(t *testing.T) {
		repo, mock := setup(t)

		mock.ExpectBegin()

		mock.ExpectQuery(authorizationPattern).
			WithArgs(2).
			WillReturnRows(
				sqlmock.NewRows([]string{"exists"}).
					AddRow(false),
			)

		mock.ExpectRollback()

		_, err := repo.GetPropertyReadinessSchedule(ctx, 2)

		if !errors.Is(err, ErrPropertyNotFound) {
			t.Fatalf("Unauthorized schedule access: %v", err)
		}
	})

	t.Run("07_portfolio_schedule_and_outstanding_totals", func(t *testing.T) {
		repo, mock := setup(t)

		authorize(mock)

		mock.ExpectQuery(totalsPattern).
			WithArgs(1, now).
			WillReturnRows(
				sqlmock.NewRows(totalColumns).
					AddRow(1, 1, 1, 1, 1, 1),
			)

		mock.ExpectQuery(schedulePattern).
			WithArgs(1, now, PropertyScheduleLimit+1).
			WillReturnRows(
				sqlmock.NewRows(scheduleColumns).
					AddRow(101, 10, "Flat A", "rental_cleaning",
						301, "confirmed", past, false).
					AddRow(102, 11, "Flat B", "airbnb_cleaning",
						302, "in_progress", past, false).
					AddRow(103, 12, "Office", "commercial_cleaning",
						303, "completed", past, false).
					AddRow(104, 10, "Flat A", "rental_cleaning",
						301, "confirmed", nil, false).
					AddRow(105, 11, "Flat B", "airbnb_cleaning",
						302, "pending", future, false).
					AddRow(106, 12, "Office", "commercial_cleaning",
						303, "confirmed", future, false),
			)

		mock.ExpectCommit()

		result, err := repo.GetPropertyReadinessSchedule(ctx, 1)

		if err != nil ||
			result.OwnerID != 1 ||
			len(result.Bookings) != 6 ||
			result.HasMore ||
			result.Outstanding.AwaitingConfirmation != 1 ||
			result.Outstanding.UpcomingCleaning != 1 ||
			result.Outstanding.OverdueCleaning != 1 ||
			result.Outstanding.CleaningInProgress != 1 ||
			result.Outstanding.AwaitingCompletionConfirmation != 1 ||
			result.Outstanding.MissingSchedule != 1 {
			t.Fatalf("Incorrect schedule: %+v %v", result, err)
		}

		expected := []string{
			"overdue_cleaning",
			"cleaning_in_progress",
			"awaiting_completion_confirmation",
			"missing_schedule",
			"awaiting_confirmation",
			"upcoming_cleaning",
		}

		for i, status := range expected {
			if result.Bookings[i].AttentionStatus != status {
				t.Fatalf("Incorrect attention status at %d", i)
			}
		}
	})

	t.Run("08_empty_portfolio_schedule", func(t *testing.T) {
		repo, mock := setup(t)

		authorize(mock)

		mock.ExpectQuery(totalsPattern).
			WithArgs(1, now).
			WillReturnRows(
				sqlmock.NewRows(totalColumns).
					AddRow(0, 0, 0, 0, 0, 0),
			)

		mock.ExpectQuery(schedulePattern).
			WithArgs(1, now, PropertyScheduleLimit+1).
			WillReturnRows(
				sqlmock.NewRows(scheduleColumns),
			)

		mock.ExpectCommit()

		result, err := repo.GetPropertyReadinessSchedule(ctx, 1)

		if err != nil ||
			result.Bookings == nil ||
			len(result.Bookings) != 0 ||
			result.HasMore ||
			result.Outstanding != (PropertyOutstandingWork{}) {
			t.Fatalf("Incorrect empty schedule: %+v %v", result, err)
		}
	})

	t.Run("09_schedule_limit_preserves_full_totals", func(t *testing.T) {
		repo, mock := setup(t)

		authorize(mock)

		count := PropertyScheduleLimit + 1

		mock.ExpectQuery(totalsPattern).
			WithArgs(1, now).
			WillReturnRows(
				sqlmock.NewRows(totalColumns).
					AddRow(0, count, 0, 0, 0, 0),
			)

		rows := sqlmock.NewRows(scheduleColumns)

		for i := 1; i <= count; i++ {
			rows.AddRow(
				i, 10, "Flat A", "rental_cleaning",
				301, "confirmed", future, false,
			)
		}

		mock.ExpectQuery(schedulePattern).
			WithArgs(1, now, count).
			WillReturnRows(rows)

		mock.ExpectCommit()

		result, err := repo.GetPropertyReadinessSchedule(ctx, 1)

		if err != nil ||
			len(result.Bookings) != PropertyScheduleLimit ||
			!result.HasMore ||
			result.Outstanding.UpcomingCleaning != count {
			t.Fatalf("Incorrect schedule limit: %+v %v", result, err)
		}
	})

	t.Run("10_database_failure_propagation", func(t *testing.T) {
		repo, mock := setup(t)

		failure := errors.New("database unavailable")

		authorize(mock)

		mock.ExpectQuery(totalsPattern).
			WithArgs(1, now).
			WillReturnError(failure)

		mock.ExpectRollback()

		_, err := repo.GetPropertyReadinessSchedule(ctx, 1)

		if !errors.Is(err, failure) {
			t.Fatalf("Database failure suppressed: %v", err)
		}

		authorize(mock)

		mock.ExpectQuery(totalsPattern).
			WithArgs(1, now).
			WillReturnRows(
				sqlmock.NewRows(totalColumns).
					AddRow(0, 0, 0, 0, 0, 0),
			)

		mock.ExpectQuery(schedulePattern).
			WithArgs(1, now, PropertyScheduleLimit+1).
			WillReturnError(failure)

		mock.ExpectRollback()

		_, err = repo.GetPropertyReadinessSchedule(ctx, 1)

		if !errors.Is(err, failure) {
			t.Fatalf("Schedule failure suppressed: %v", err)
		}
	})
}
