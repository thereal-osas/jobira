package propertyprofiles

import (
	"context"
	"database/sql"
	"errors"
	"testing"
	"time"

	"github.com/DATA-DOG/go-sqlmock"
)

func TestPropertyCleaningHistoryAcceptance(t *testing.T) {
	ctx := context.Background()
	now := time.Now().UTC()

	memoryPattern := `(?s)SELECT.*p.cleaning_instructions.*FROM property_profiles p.*p.id = \$1.*p.owner_user_id = \$2.*p.company_id IS NULL.*p.is_active = TRUE.*personal_cleaning.*u.role = 'client'.*u.account_family = 'household'.*u.account_status = 'active'`

	historyPattern := `(?s)SELECT.*b.provider_company_id.*FROM bookings b.*b.property_id = \$1.*b.client_id = \$2.*b.hiring_company_id IS NULL.*b.status IN \('completed', 'closed'\).*ORDER BY.*LIMIT \$3`

	repeatPattern := `(?s)SELECT.*p.cleaning_instructions.*FROM property_profiles p.*JOIN bookings b ON b.property_id = p.id.*p.id = \$1.*p.owner_user_id = \$2.*p.company_id IS NULL.*p.is_active = TRUE.*personal_cleaning.*u.role = 'client'.*u.account_family = 'household'.*u.account_status = 'active'.*b.id = \$3.*b.client_id = \$2.*b.hiring_company_id IS NULL.*b.cleaner_id > 0.*b.status IN \('completed', 'closed'\)`

	memoryColumns := []string{
		"id", "name", "cleaning_instructions", "updated_at",
	}

	historyColumns := []string{
		"id", "job_id", "cleaner_id", "provider_company_id",
		"status", "scheduled_at", "completed_at", "closed_at",
		"client_confirmed_completion", "client_rating",
		"client_would_hire_again",
	}

	repeatColumns := []string{
		"property_id", "booking_id", "cleaner_id",
		"cleaning_instructions",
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

	expectMemory := func(mock sqlmock.Sqlmock) {
		mock.ExpectBegin()

		mock.ExpectQuery(memoryPattern).
			WithArgs(10, 1).
			WillReturnRows(
				sqlmock.NewRows(memoryColumns).
					AddRow(10, "Home", "Kitchen first", now),
			)
	}

	t.Run("01_invalid_identifiers", func(t *testing.T) {
		repo := NewSQLRepository(nil)

		for _, ids := range [][2]uint{
			{0, 1}, {1, 0}, {0, 0},
		} {
			_, err := repo.GetPropertyCleaningHistory(
				ctx, ids[0], ids[1],
			)

			if !errors.Is(err, ErrInvalidInput) {
				t.Fatalf("Invalid history identifiers: %v", err)
			}
		}

		for _, ids := range [][3]uint{
			{0, 1, 1}, {1, 0, 1}, {1, 1, 0},
		} {
			_, err := repo.PreparePropertyRepeatBooking(
				ctx, ids[0], ids[1], ids[2],
			)

			if !errors.Is(err, ErrInvalidInput) {
				t.Fatalf("Invalid repeat identifiers: %v", err)
			}
		}
	})

	t.Run("02_repeat_candidate_status_policy", func(t *testing.T) {
		for _, status := range []string{
			"completed", "closed",
		} {
			if !propertyRepeatBookingCandidate(status, 1) {
				t.Fatalf("Valid candidate denied: %s", status)
			}
		}

		for _, status := range []string{
			"pending", "confirmed", "in_progress", "cancelled", "",
		} {
			if propertyRepeatBookingCandidate(status, 1) {
				t.Fatalf("Invalid candidate accepted: %s", status)
			}
		}

		if propertyRepeatBookingCandidate("closed", 0) {
			t.Fatal("Missing cleaner accepted")
		}
	})

	t.Run("03_owner_history_and_latest_repeat_candidate", func(t *testing.T) {
		repo, mock := setup(t)

		expectMemory(mock)

		mock.ExpectQuery(historyPattern).
			WithArgs(10, 1, PropertyCleaningHistoryLimit).
			WillReturnRows(
				sqlmock.NewRows(historyColumns).
					AddRow(
						101, 201, 301, nil, "closed",
						now, now, now, true, 5, true,
					).
					AddRow(
						100, 200, 300, 50, "completed",
						now, now, nil, false, nil, nil,
					),
			)

		mock.ExpectCommit()

		result, err := repo.GetPropertyCleaningHistory(ctx, 1, 10)

		if err != nil ||
			len(result.Bookings) != 2 ||
			result.Memory.CleaningInstructions != "Kitchen first" ||
			result.LatestRepeatBookingID == nil ||
			*result.LatestRepeatBookingID != 101 ||
			!result.Bookings[0].RepeatBookingCandidate ||
			result.Bookings[1].ProviderCompanyID == nil ||
			*result.Bookings[1].ProviderCompanyID != 50 {
			t.Fatalf("Incorrect property history: %+v %v", result, err)
		}
	})

	t.Run("04_empty_property_history", func(t *testing.T) {
		repo, mock := setup(t)

		expectMemory(mock)

		mock.ExpectQuery(historyPattern).
			WithArgs(10, 1, PropertyCleaningHistoryLimit).
			WillReturnRows(
				sqlmock.NewRows(historyColumns),
			)

		mock.ExpectCommit()

		result, err := repo.GetPropertyCleaningHistory(ctx, 1, 10)

		if err != nil ||
			result.Bookings == nil ||
			len(result.Bookings) != 0 ||
			result.LatestRepeatBookingID != nil ||
			result.HistoryLimit != 100 {
			t.Fatalf("Incorrect empty history: %+v %v", result, err)
		}
	})

	t.Run("05_unauthorized_property_history", func(t *testing.T) {
		repo, mock := setup(t)

		mock.ExpectBegin()

		mock.ExpectQuery(memoryPattern).
			WithArgs(10, 2).
			WillReturnError(sql.ErrNoRows)

		mock.ExpectRollback()

		_, err := repo.GetPropertyCleaningHistory(ctx, 2, 10)

		if !errors.Is(err, ErrPropertyNotFound) {
			t.Fatalf("Unauthorized history access: %v", err)
		}
	})

	t.Run("06_repeat_preparation_uses_current_preferences", func(t *testing.T) {
		repo, mock := setup(t)

		mock.ExpectQuery(repeatPattern).
			WithArgs(10, 1, 101).
			WillReturnRows(
				sqlmock.NewRows(repeatColumns).
					AddRow(10, 101, 301, "Updated instructions"),
			)

		result, err := repo.PreparePropertyRepeatBooking(
			ctx, 1, 10, 101,
		)

		if err != nil ||
			result.PropertyID != 10 ||
			result.OriginalBookingID != 101 ||
			result.CleanerID != 301 ||
			result.CurrentCleaningInstructions != "Updated instructions" ||
			result.BookingRequestPath !=
				"/repeat-bookings/bookings/101/book-again" ||
			!result.RequiresAvailabilityConfirmation {
			t.Fatalf("Incorrect repeat preparation: %+v %v", result, err)
		}
	})

	t.Run("07_cross_property_repeat_denial", func(t *testing.T) {
		repo, mock := setup(t)

		mock.ExpectQuery(repeatPattern).
			WithArgs(20, 1, 101).
			WillReturnError(sql.ErrNoRows)

		_, err := repo.PreparePropertyRepeatBooking(
			ctx, 1, 20, 101,
		)

		if !errors.Is(err, ErrPropertyNotFound) {
			t.Fatalf("Cross-property repeat accepted: %v", err)
		}
	})

	t.Run("08_cross_owner_repeat_denial", func(t *testing.T) {
		repo, mock := setup(t)

		mock.ExpectQuery(repeatPattern).
			WithArgs(10, 2, 101).
			WillReturnError(sql.ErrNoRows)

		_, err := repo.PreparePropertyRepeatBooking(
			ctx, 2, 10, 101,
		)

		if !errors.Is(err, ErrPropertyNotFound) {
			t.Fatalf("Cross-owner repeat accepted: %v", err)
		}
	})

	t.Run("09_ineligible_repeat_booking_denial", func(t *testing.T) {
		repo, mock := setup(t)

		mock.ExpectQuery(repeatPattern).
			WithArgs(10, 1, 102).
			WillReturnError(sql.ErrNoRows)

		_, err := repo.PreparePropertyRepeatBooking(
			ctx, 1, 10, 102,
		)

		if !errors.Is(err, ErrPropertyNotFound) {
			t.Fatalf("Ineligible repeat booking accepted: %v", err)
		}
	})

	t.Run("10_database_failure_propagation", func(t *testing.T) {
		repo, mock := setup(t)
		failure := errors.New("database unavailable")

		expectMemory(mock)

		mock.ExpectQuery(historyPattern).
			WithArgs(10, 1, PropertyCleaningHistoryLimit).
			WillReturnError(failure)

		mock.ExpectRollback()

		_, err := repo.GetPropertyCleaningHistory(ctx, 1, 10)

		if !errors.Is(err, failure) {
			t.Fatalf("History failure suppressed: %v", err)
		}

		mock.ExpectQuery(repeatPattern).
			WithArgs(10, 1, 101).
			WillReturnError(failure)

		_, err = repo.PreparePropertyRepeatBooking(
			ctx, 1, 10, 101,
		)

		if !errors.Is(err, failure) {
			t.Fatalf("Repeat preparation failure suppressed: %v", err)
		}
	})
}
