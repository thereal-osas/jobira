package companyaccounts

import (
	"context"
	"errors"
	"testing"

	"github.com/DATA-DOG/go-sqlmock"
)

func TestSmallTeamIntelligenceAcceptance(t *testing.T) {
	ctx := context.Background()

	t.Run("01_invalid_identifiers", func(t *testing.T) {
		repo := NewSQLRepository(nil)

		_, err := repo.GetSmallTeamPerformanceDashboard(ctx, 0, 1)
		if !errors.Is(err, ErrInvalidInput) {
			t.Fatalf("expected invalid input, got %v", err)
		}
	})

	t.Run("02_owner_only_authorization", func(t *testing.T) {
		db, mock, err := sqlmock.New()
		if err != nil {
			t.Fatal(err)
		}
		defer db.Close()

		mock.ExpectBegin()
		mock.ExpectQuery(
			`(?s)SELECT c.id, c.owner_id, c.name.*c.account_type = 'small_team'.*actor.id = c.owner_id.*requester.role = 'owner'`,
		).WithArgs(10, 20).WillReturnRows(
			sqlmock.NewRows([]string{"id", "owner_id", "name"}),
		)
		mock.ExpectRollback()

		_, err = NewSQLRepository(db).
			GetSmallTeamPerformanceDashboard(ctx, 10, 20)

		if !errors.Is(err, ErrForbidden) {
			t.Fatalf("expected forbidden, got %v", err)
		}

		if err := mock.ExpectationsWereMet(); err != nil {
			t.Fatal(err)
		}
	})

	t.Run("03_workspace_and_member_activity", func(t *testing.T) {
		db, mock, err := sqlmock.New()
		if err != nil {
			t.Fatal(err)
		}
		defer db.Close()

		mock.ExpectBegin()

		mock.ExpectQuery(`SELECT c.id, c.owner_id, c.name`).
			WithArgs(10, 1).
			WillReturnRows(
				sqlmock.NewRows([]string{"id", "owner_id", "name"}).
					AddRow(10, 1, "Small Team"),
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
			`(?s)WITH booking_values AS.*WHERE b.provider_company_id = \$1`,
		).WithArgs(10).WillReturnRows(
			sqlmock.NewRows([]string{
				"total", "completed", "confirmed",
				"upcoming", "cancelled", "fixed",
				"hourly", "value", "recent",
				"future", "missing", "minutes",
			}).AddRow(
				6, 4, 3, 1, 1,
				8000, 4000, 12000,
				12000, 3000, 0, 360,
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
			GetSmallTeamPerformanceDashboard(ctx, 10, 1)

		if err != nil {
			t.Fatal(err)
		}

		if result.ActiveMembers != 3 || len(result.Members) != 3 {
			t.Fatalf("incorrect team membership: %+v", result)
		}

		if result.EstimatedTotalValuePence != 12000 ||
			result.PaymentReceiptVerified {
			t.Fatalf("incorrect financial reporting: %+v", result)
		}

		for _, member := range result.Members {
			if member.AttributedBookings != 2 ||
				member.ConfirmedCompletions != 1 ||
				member.ScheduledCleaningMinutes != 120 {
				t.Fatalf("incorrect member activity: %+v", member)
			}
		}

		if err := mock.ExpectationsWereMet(); err != nil {
			t.Fatal(err)
		}
	})

	t.Run("04_cross_workspace_denial", func(t *testing.T) {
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
			GetSmallTeamPerformanceDashboard(ctx, 99, 1)

		if !errors.Is(err, ErrForbidden) {
			t.Fatalf("expected forbidden, got %v", err)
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
			GetSmallTeamPerformanceDashboard(ctx, 10, 1)

		if !errors.Is(err, expected) {
			t.Fatalf("expected database failure, got %v", err)
		}

		if err := mock.ExpectationsWereMet(); err != nil {
			t.Fatal(err)
		}
	})
}
