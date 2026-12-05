package companyaccounts

import (
	"context"
	"database/sql"
	"errors"
	"testing"

	"github.com/DATA-DOG/go-sqlmock"
)

func TestDuoIntelligenceAcceptance(t *testing.T) {
	ctx := context.Background()

	t.Run("01_invalid_identifiers", func(t *testing.T) {
		repo := &SQLRepository{}

		for _, ids := range [][2]uint{
			{0, 1},
			{1, 0},
			{0, 0},
		} {
			_, err := repo.GetDuoPartnershipDashboard(
				ctx, ids[0], ids[1],
			)

			if !errors.Is(err, ErrInvalidInput) {
				t.Fatalf("Expected invalid input: %v", err)
			}
		}
	})

	t.Run("02_workspace_authorization", func(t *testing.T) {
		db, mock, err := sqlmock.New()
		if err != nil {
			t.Fatal(err)
		}
		defer db.Close()

		mock.ExpectBegin()

		mock.ExpectQuery(
			`(?s)SELECT c.id, c.owner_id, c.name.*c.account_type = 'duo'.*requester.status = 'active'`,
		).
			WithArgs(uint(10), uint(99)).
			WillReturnError(sql.ErrNoRows)

		mock.ExpectRollback()

		repo := NewSQLRepository(db)

		_, err = repo.GetDuoPartnershipDashboard(
			ctx, 10, 99,
		)

		if !errors.Is(err, ErrForbidden) {
			t.Fatalf("Expected forbidden: %v", err)
		}

		if err := mock.ExpectationsWereMet(); err != nil {
			t.Fatal(err)
		}
	})

	t.Run("03_partnership_capacity", func(t *testing.T) {
		for count, expected := range map[int]bool{
			-1: false,
			0:  false,
			1:  false,
			2:  true,
			3:  false,
			4:  false,
		} {
			if duoPartnershipReady(count) != expected {
				t.Fatalf(
					"Incorrect readiness for %d partners",
					count,
				)
			}
		}
	})

	t.Run("04_dashboard_and_financial_attribution", func(t *testing.T) {
		db, mock, err := sqlmock.New()
		if err != nil {
			t.Fatal(err)
		}
		defer db.Close()

		mock.ExpectBegin()

		mock.ExpectQuery(
			`SELECT c.id, c.owner_id, c.name`,
		).
			WithArgs(uint(10), uint(2)).
			WillReturnRows(
				sqlmock.NewRows([]string{
					"id", "owner_id", "name",
				}).AddRow(10, 1, "Test Duo"),
			)

		mock.ExpectQuery(
			`SELECT u.id, u.full_name, cm.role`,
		).
			WithArgs(uint(10), uint(1)).
			WillReturnRows(
				sqlmock.NewRows([]string{
					"id", "full_name", "role",
				}).
					AddRow(1, "Partner One", "owner").
					AddRow(2, "Partner Two", "cleaner"),
			)

		mock.ExpectQuery(
			`(?s)WITH booking_values AS.*WHERE b.provider_company_id = \$1`,
		).
			WithArgs(uint(10)).
			WillReturnRows(
				sqlmock.NewRows([]string{
					"total",
					"completed",
					"confirmed",
					"upcoming",
					"cancelled",
					"fixed",
					"hourly",
					"total_value",
					"last_30",
					"upcoming_value",
					"missing_rate",
					"minutes",
				}).AddRow(
					8, 5, 4, 2, 1,
					10000, 7500, 17500,
					12500, 6000, 1, 420,
				),
			)

		mock.ExpectCommit()

		repo := NewSQLRepository(db)

		result, err := repo.GetDuoPartnershipDashboard(
			ctx, 10, 2,
		)

		if err != nil {
			t.Fatal(err)
		}

		if result.ActivePartners != 2 ||
			!result.PartnershipReady ||
			result.OwnerID != 1 ||
			result.CompanyID != 10 ||
			result.PartnerCapacity != 2 ||
			len(result.Partners) != 2 {
			t.Fatalf("Incorrect partnership: %+v", result)
		}

		if result.TotalBookings != 8 ||
			result.CompletedBookings != 5 ||
			result.ConfirmedCompletions != 4 ||
			result.UpcomingBookings != 2 ||
			result.CancelledBookings != 1 ||
			result.EstimatedFixedValuePence != 10000 ||
			result.EstimatedHourlyValuePence != 7500 ||
			result.EstimatedTotalValuePence != 17500 ||
			result.EstimatedLast30DaysPence != 12500 ||
			result.EstimatedUpcomingValuePence != 6000 ||
			result.BookingsWithoutApprovedRate != 1 ||
			result.ScheduledCleaningMinutes != 420 ||
			result.PaymentReceiptVerified ||
			result.Currency != "GBP" {
			t.Fatalf("Incorrect financial mapping: %+v", result)
		}

		if err := mock.ExpectationsWereMet(); err != nil {
			t.Fatal(err)
		}
	})

	t.Run("05_database_failure_propagation", func(t *testing.T) {
		db, mock, err := sqlmock.New()
		if err != nil {
			t.Fatal(err)
		}
		defer db.Close()

		expected := errors.New("database unavailable")

		mock.ExpectBegin()

		mock.ExpectQuery(
			`SELECT c.id, c.owner_id, c.name`,
		).
			WithArgs(uint(10), uint(1)).
			WillReturnError(expected)

		mock.ExpectRollback()

		repo := NewSQLRepository(db)

		_, err = repo.GetDuoPartnershipDashboard(
			ctx, 10, 1,
		)

		if !errors.Is(err, expected) {
			t.Fatalf("Incorrect error: %v", err)
		}

		if err := mock.ExpectationsWereMet(); err != nil {
			t.Fatal(err)
		}
	})
}
