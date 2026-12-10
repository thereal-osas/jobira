package companyaccounts

import (
	"context"
	"errors"
	"testing"

	"github.com/DATA-DOG/go-sqlmock"
)

func TestCompanyWorkforceAcceptance(t *testing.T) {
	ctx := context.Background()

	t.Run("01_invalid_identifiers", func(t *testing.T) {
		_, err := NewSQLRepository(nil).
			GetCompanyWorkforceDashboard(ctx, 0, 1)

		if !errors.Is(err, ErrInvalidInput) {
			t.Fatalf("Expected invalid input: %v", err)
		}
	})

	t.Run("02_company_owner_authorization", func(t *testing.T) {
		db, mock, err := sqlmock.New()
		if err != nil {
			t.Fatal(err)
		}
		defer db.Close()

		mock.ExpectBegin()

		mock.ExpectQuery(
			`(?s)SELECT c.id, c.owner_id, c.name.*c.account_type = 'company'.*owner.role = 'company'.*owner.account_family = 'company'.*actor.id = c.owner_id.*requester.role = 'owner'`,
		).WithArgs(10, 2).WillReturnRows(
			sqlmock.NewRows([]string{"id", "owner_id", "name"}),
		)

		mock.ExpectRollback()

		_, err = NewSQLRepository(db).
			GetCompanyWorkforceDashboard(ctx, 10, 2)

		if !errors.Is(err, ErrForbidden) {
			t.Fatalf("Unauthorized access: %v", err)
		}

		if err := mock.ExpectationsWereMet(); err != nil {
			t.Fatal(err)
		}
	})

	t.Run("03_workforce_performance_and_seat_separation", func(t *testing.T) {
		db, mock, err := sqlmock.New()
		if err != nil {
			t.Fatal(err)
		}
		defer db.Close()

		mock.ExpectBegin()

		mock.ExpectQuery(`SELECT c.id, c.owner_id, c.name`).
			WithArgs(10, 1).WillReturnRows(
			sqlmock.NewRows([]string{"id", "owner_id", "name"}).
				AddRow(10, 1, "Cleaning Company"),
		)

		mock.ExpectQuery(
			`(?s)SELECT u.id, u.full_name, cm.role.*cm.company_id = \$1.*cm.status = 'active'.*u.account_status = 'active'`,
		).WithArgs(10, 1).WillReturnRows(
			sqlmock.NewRows([]string{"id", "full_name", "role"}).
				AddRow(1, "Owner", "owner").
				AddRow(2, "Cleaner A", "cleaner").
				AddRow(3, "Cleaner B", "cleaner"),
		)

		mock.ExpectQuery(
			`(?s)SELECT.*COUNT.*cm.role = 'admin'.*cm.role IN \('admin','cleaner'\).*FROM company_members`,
		).WithArgs(10).WillReturnRows(
			sqlmock.NewRows([]string{"admins", "seats"}).
				AddRow(1, 3),
		)

		mock.ExpectQuery(
			`(?s)WITH booking_values AS.*WHERE b.provider_company_id = \$1`,
		).WithArgs(10).WillReturnRows(
			sqlmock.NewRows([]string{
				"total", "completed", "confirmed",
				"upcoming", "cancelled", "fixed",
				"hourly", "value", "recent",
				"future", "missing", "minutes",
			}).AddRow(
				6, 4, 3, 1, 1,
				10000, 5000, 15000,
				15000, 4000, 0, 360,
			),
		)

		for i := 1; i <= 3; i++ {
			mock.ExpectQuery(
				`(?s)SELECT.*COUNT.*FROM bookings.*provider_company_id = \$1.*cleaner_id = \$2`,
			).WithArgs(10, i).WillReturnRows(
				sqlmock.NewRows([]string{
					"total", "completed", "confirmed",
					"upcoming", "cancelled", "minutes",
				}).AddRow(2, 1, 1, 0, 0, 120),
			)
		}

		mock.ExpectCommit()

		result, err := NewSQLRepository(db).
			GetCompanyWorkforceDashboard(ctx, 10, 1)

		if err != nil {
			t.Fatal(err)
		}

		if result.ActiveInternalCleaners != 2 ||
			result.ActiveAdministrators != 1 ||
			result.ActiveWorkspaceOwners != 1 ||
			result.InternalSeatsUsed != 3 {
			t.Fatalf("Incorrect workforce separation: %+v", result)
		}

		if result.EstimatedTotalValuePence != 15000 ||
			result.PaymentReceiptVerified {
			t.Fatalf("Incorrect financial estimates: %+v", result)
		}

		for _, member := range result.Members {
			if member.AttributedBookings != 2 ||
				member.ConfirmedCompletions != 1 ||
				member.ScheduledCleaningMinutes != 120 {
				t.Fatalf("Incorrect member performance: %+v", member)
			}
		}

		if err := mock.ExpectationsWereMet(); err != nil {
			t.Fatal(err)
		}
	})

	t.Run("04_cross_company_isolation", func(t *testing.T) {
		db, mock, err := sqlmock.New()
		if err != nil {
			t.Fatal(err)
		}
		defer db.Close()

		mock.ExpectBegin()

		mock.ExpectQuery(
			`(?s)SELECT c.id, c.owner_id, c.name.*requester.company_id = c.id.*requester.user_id = \$2.*c.id = \$1`,
		).WithArgs(99, 1).WillReturnRows(
			sqlmock.NewRows([]string{"id", "owner_id", "name"}),
		)

		mock.ExpectRollback()

		_, err = NewSQLRepository(db).
			GetCompanyWorkforceDashboard(ctx, 99, 1)

		if !errors.Is(err, ErrForbidden) {
			t.Fatalf("Company isolation failed: %v", err)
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

		mock.ExpectBegin().WillReturnError(expected)

		_, err = NewSQLRepository(db).
			GetCompanyWorkforceDashboard(ctx, 10, 1)

		if !errors.Is(err, expected) {
			t.Fatalf("Database failure swallowed: %v", err)
		}

		if err := mock.ExpectationsWereMet(); err != nil {
			t.Fatal(err)
		}
	})
}
