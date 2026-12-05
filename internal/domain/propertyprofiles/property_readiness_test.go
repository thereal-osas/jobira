package propertyprofiles

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/DATA-DOG/go-sqlmock"
)

func TestPropertyReadinessAcceptance(t *testing.T) {
	ctx := context.Background()
	now := time.Now().UTC()

	authorizationPattern := `(?s)SELECT EXISTS.*FROM users.*id = \$1.*role = 'client'.*account_family = 'business_client'.*account_status = 'active'`

	dashboardPattern := `(?s)SELECT.*p.property_type.*FROM property_profiles p.*LEFT JOIN bookings b.*b.property_id = p.id.*b.client_id = p.owner_user_id.*b.hiring_company_id IS NULL.*p.owner_user_id = \$1.*p.company_id IS NULL.*p.is_active = TRUE.*rental_cleaning.*airbnb_cleaning.*commercial_cleaning.*GROUP BY.*ORDER BY`

	columns := []string{
		"id", "name", "property_type", "property_purpose",
		"has_instructions", "pending", "confirmed",
		"in_progress", "completed",
		"last_completion", "next_cleaning",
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

		_, err := repo.GetPropertyReadinessDashboard(ctx, 0)

		if !errors.Is(err, ErrInvalidInput) {
			t.Fatalf("Invalid owner accepted: %v", err)
		}
	})

	t.Run("02_in_progress_status_priority", func(t *testing.T) {
		entry := PropertyReadinessEntry{
			InProgressBookings: 1,
			ConfirmedBookings:  2,
			PendingBookings:    3,
		}

		if propertyCleaningStatus(entry) != "cleaning_in_progress" {
			t.Fatal("Incorrect in-progress priority")
		}
	})

	t.Run("03_confirmed_status_priority", func(t *testing.T) {
		entry := PropertyReadinessEntry{
			ConfirmedBookings: 1,
			PendingBookings:   2,
		}

		if propertyCleaningStatus(entry) != "cleaning_scheduled" {
			t.Fatal("Incorrect confirmed priority")
		}
	})

	t.Run("04_pending_status", func(t *testing.T) {
		entry := PropertyReadinessEntry{
			PendingBookings: 1,
		}

		if propertyCleaningStatus(entry) != "awaiting_confirmation" {
			t.Fatal("Incorrect pending status")
		}
	})

	t.Run("05_no_active_cleaning_status", func(t *testing.T) {
		for _, entry := range []PropertyReadinessEntry{
			{},
			{CompletedBookings: 10},
		} {
			if propertyCleaningStatus(entry) != "no_active_cleaning" {
				t.Fatal("Historical cleaning incorrectly treated as active")
			}
		}
	})

	t.Run("06_exclusive_portfolio_totals", func(t *testing.T) {
		result := PropertyReadinessDashboard{}

		result.addProperty(PropertyReadinessEntry{
			InProgressBookings: 1,
			ConfirmedBookings:  1,
		})

		result.addProperty(PropertyReadinessEntry{
			ConfirmedBookings: 1,
			PendingBookings:   1,
		})

		result.addProperty(PropertyReadinessEntry{
			PendingBookings: 1,
		})

		result.addProperty(PropertyReadinessEntry{})

		if result.ActiveProperties != 4 ||
			result.PropertiesWithCleaningInProgress != 1 ||
			result.PropertiesWithScheduledCleaning != 1 ||
			result.PropertiesAwaitingConfirmation != 1 ||
			result.PropertiesWithoutActiveCleaning != 1 {
			t.Fatalf("Incorrect portfolio totals: %+v", result)
		}
	})

	t.Run("07_business_owner_authorization", func(t *testing.T) {
		repo, mock := setup(t)

		mock.ExpectBegin()

		mock.ExpectQuery(authorizationPattern).
			WithArgs(2).
			WillReturnRows(
				sqlmock.NewRows([]string{"exists"}).
					AddRow(false),
			)

		mock.ExpectRollback()

		_, err := repo.GetPropertyReadinessDashboard(ctx, 2)

		if !errors.Is(err, ErrPropertyNotFound) {
			t.Fatalf("Unauthorized dashboard access: %v", err)
		}
	})

	t.Run("08_multi_property_dashboard", func(t *testing.T) {
		repo, mock := setup(t)

		authorize(mock)

		next := now.Add(24 * time.Hour)

		mock.ExpectQuery(dashboardPattern).
			WithArgs(1).
			WillReturnRows(
				sqlmock.NewRows(columns).
					AddRow(
						10, "Apartment A", "flat",
						"rental_cleaning", true,
						0, 1, 0, 3, now, next,
					).
					AddRow(
						11, "Apartment B", "airbnb",
						"airbnb_cleaning", false,
						1, 0, 0, 0, nil, nil,
					).
					AddRow(
						12, "Office", "office",
						"commercial_cleaning", true,
						0, 0, 1, 5, now, nil,
					),
			)

		mock.ExpectCommit()

		result, err := repo.GetPropertyReadinessDashboard(ctx, 1)

		if err != nil ||
			result.OwnerID != 1 ||
			result.ActiveProperties != 3 ||
			len(result.Properties) != 3 ||
			result.PropertiesWithScheduledCleaning != 1 ||
			result.PropertiesAwaitingConfirmation != 1 ||
			result.PropertiesWithCleaningInProgress != 1 ||
			result.Properties[0].NextScheduledCleaning == nil ||
			!result.Properties[0].NextScheduledCleaning.Equal(next) ||
			!result.Properties[0].HasCleaningInstructions ||
			result.Properties[1].HasCleaningInstructions {
			t.Fatalf("Incorrect portfolio dashboard: %+v %v", result, err)
		}
	})

	t.Run("09_empty_portfolio", func(t *testing.T) {
		repo, mock := setup(t)

		authorize(mock)

		mock.ExpectQuery(dashboardPattern).
			WithArgs(1).
			WillReturnRows(
				sqlmock.NewRows(columns),
			)

		mock.ExpectCommit()

		result, err := repo.GetPropertyReadinessDashboard(ctx, 1)

		if err != nil ||
			result.Properties == nil ||
			len(result.Properties) != 0 ||
			result.ActiveProperties != 0 {
			t.Fatalf("Incorrect empty portfolio: %+v %v", result, err)
		}
	})

	t.Run("10_database_failure_propagation", func(t *testing.T) {
		repo, mock := setup(t)

		failure := errors.New("database unavailable")

		authorize(mock)

		mock.ExpectQuery(dashboardPattern).
			WithArgs(1).
			WillReturnError(failure)

		mock.ExpectRollback()

		_, err := repo.GetPropertyReadinessDashboard(ctx, 1)

		if !errors.Is(err, failure) {
			t.Fatalf("Database failure suppressed: %v", err)
		}
	})
}
