package accountclosure

import (
	"context"
	"errors"
	"testing"

	"github.com/DATA-DOG/go-sqlmock"
)

func TestPersistedFinancialObligations(t *testing.T) {
	columns := []string{
		"bookings",
		"agreements",
		"disputes",
		"payments",
		"subscriptions",
		"authorizations",
		"recurring",
		"seats",
	}

	t.Run("all_obligations_loaded", func(t *testing.T) {
		db, mock, err := sqlmock.New(
			sqlmock.QueryMatcherOption(sqlmock.QueryMatcherEqual),
		)
		if err != nil {
			t.Fatal(err)
		}
		defer db.Close()

		mock.ExpectQuery(financialObligationsQuery).
			WithArgs(uint(42)).
			WillReturnRows(
				sqlmock.NewRows(columns).
					AddRow(1, 2, 3, 4, 5, 6, 7, 8),
			)

		got, err := ReadFinancialObligations(
			context.Background(), db, 42,
		)
		if err != nil {
			t.Fatal(err)
		}

		if got.Existing.ConfirmedBookings != 1 ||
			got.Existing.OutstandingAgreements != 2 ||
			got.Existing.UnresolvedDisputes != 3 ||
			got.Existing.OutstandingPayments != 4 ||
			got.RenewableSubscriptions != 5 ||
			got.PendingPaymentAuthorizations != 6 ||
			got.OutstandingRecurringAppointments != 7 ||
			got.PendingSeatPurchases != 8 {
			t.Fatalf("incorrect obligations: %+v", got)
		}

		state, err := CompleteFinancialClosure(StateClosing, got)

		if state != StateClosing ||
			!errors.Is(err, ErrOutstandingObligations) {
			t.Fatalf("closure not blocked: %s %v", state, err)
		}

		if err := mock.ExpectationsWereMet(); err != nil {
			t.Fatal(err)
		}
	})

	t.Run("zero_obligations", func(t *testing.T) {
		db, mock, err := sqlmock.New(
			sqlmock.QueryMatcherOption(sqlmock.QueryMatcherEqual),
		)
		if err != nil {
			t.Fatal(err)
		}
		defer db.Close()

		mock.ExpectQuery(financialObligationsQuery).
			WithArgs(uint(42)).
			WillReturnRows(
				sqlmock.NewRows(columns).
					AddRow(0, 0, 0, 0, 0, 0, 0, 0),
			)

		got, err := ReadFinancialObligations(
			context.Background(), db, 42,
		)
		if err != nil || got.Outstanding() {
			t.Fatalf("unexpected obligations: %+v %v", got, err)
		}

		if err := mock.ExpectationsWereMet(); err != nil {
			t.Fatal(err)
		}
	})

	t.Run("database_failure", func(t *testing.T) {
		db, mock, err := sqlmock.New(
			sqlmock.QueryMatcherOption(sqlmock.QueryMatcherEqual),
		)
		if err != nil {
			t.Fatal(err)
		}
		defer db.Close()

		failure := errors.New("database unavailable")

		mock.ExpectQuery(financialObligationsQuery).
			WithArgs(uint(42)).
			WillReturnError(failure)

		_, err = ReadFinancialObligations(
			context.Background(), db, 42,
		)

		if !errors.Is(err, failure) {
			t.Fatalf("database failure lost: %v", err)
		}

		if err := mock.ExpectationsWereMet(); err != nil {
			t.Fatal(err)
		}
	})

	t.Run("invalid_identity", func(t *testing.T) {
		_, err := ReadFinancialObligations(
			context.Background(), nil, 0,
		)

		if !errors.Is(err, ErrInvalidObligations) {
			t.Fatalf("invalid identity accepted: %v", err)
		}
	})
}
