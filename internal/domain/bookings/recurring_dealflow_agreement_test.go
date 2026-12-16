package bookings

import (
	"context"
	"database/sql"
	"errors"
	"testing"

	"github.com/DATA-DOG/go-sqlmock"
)

func TestRecurringDealFlowAgreementResolution(t *testing.T) {
	databaseErr := errors.New("forced database failure")

	cases := []struct {
		name        string
		status      string
		linked      bool
		application bool
		stage       string
		want        error
	}{
		{"ordinary_recurring", "", false, false, "missing", nil},
		{"active_denied", "active", false, true, "", ErrBookingConflict},
		{"rejected_denied", "rejected", false, true, "", ErrBookingConflict},
		{"cancelled_denied", "cancelled", false, true, "", ErrBookingConflict},
		{"accepted_unlinked_inherited", "accepted", false, true, "valid", nil},
		{"accepted_unlinked_terms_missing", "accepted", false, true, "terms_missing", ErrBookingConflict},
		{"accepted_unlinked_database_failure", "accepted", false, true, "terms_error", databaseErr},
		{"accepted_unlinked_invalid_terms", "accepted", false, true, "invalid", ErrInvalidRateAgreement},
		{"accepted_unlinked_application_omitted", "accepted", false, false, "", ErrInvalidInput},
		{"application_omission_denied", "accepted", true, false, "", ErrInvalidInput},
		{"negotiation_database_failure", "", false, true, "error", databaseErr},
		{"original_booking_not_completed_reuse_denied", "accepted", true, true, "", ErrBookingExists},
		{"accepted_terms_database_failure_reuse_denied", "accepted", true, true, "", ErrBookingExists},
		{"invalid_financial_terms_reuse_denied", "accepted", true, true, "", ErrBookingExists},
		{"accepted_terms_inherited_reuse_denied", "accepted", true, true, "", ErrBookingExists},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			db, mock, err := sqlmock.New()
			if err != nil {
				t.Fatal(err)
			}
			defer db.Close()

			params := CreateRecurringSeriesParams{
				JobID:     10,
				CleanerID: 30,
				ClientID:  5,
			}

			applicationID := uint(70)

			if tc.application {
				params.ApplicationID = &applicationID
			}

			mock.ExpectBegin()

			query := mock.ExpectQuery(
				`SELECT n.id, n.application_id, n.status, n.booking_id`,
			).WithArgs(uint(10), uint(30), uint(5))

			switch tc.stage {
			case "missing":
				query.WillReturnError(sql.ErrNoRows)
			case "error":
				query.WillReturnError(databaseErr)
			default:
				var linked interface{}
				if tc.linked {
					linked = int64(100)
				}

				query.WillReturnRows(
					sqlmock.NewRows([]string{
						"id", "application_id", "status", "booking_id",
					}).AddRow(80, 70, tc.status, linked),
				)
			}

			if tc.status == "accepted" && !tc.linked && tc.application {
				terms := mock.ExpectQuery(
					`SELECT o.amount_pence, o.currency, o.rate_type, o.payment_method`,
				)
				if tc.linked {
					terms.WithArgs(uint(80), uint(10), uint(5), uint(30))
				} else {
					terms.WithArgs(uint(80))
				}

				switch tc.stage {
				case "terms_missing":
					terms.WillReturnError(sql.ErrNoRows)
				case "terms_error":
					terms.WillReturnError(databaseErr)
				default:
					amount := int64(2000)
					if tc.stage == "invalid" {
						amount = 0
					}

					terms.WillReturnRows(
						sqlmock.NewRows([]string{
							"amount_pence", "currency",
							"rate_type", "payment_method",
						}).AddRow(amount, "GBP", "hourly", "cash"),
					)
				}
			}

			mock.ExpectRollback()

			tx, err := db.Begin()
			if err != nil {
				t.Fatal(err)
			}

			agreement, err := loadRecurringDealFlowAgreement(
				context.Background(), tx, params,
			)

			if !errors.Is(err, tc.want) {
				t.Fatalf("expected %v, got %v", tc.want, err)
			}

			if tc.stage == "valid" {
				if agreement == nil ||
					agreement.AmountPence != 2000 ||
					agreement.Currency != "GBP" ||
					agreement.RateType != "hourly" ||
					agreement.PaymentMethod != "cash" {
					t.Fatalf("incorrect inherited terms: %+v", agreement)
				}
			} else if agreement != nil {
				t.Fatalf("unexpected agreement: %+v", agreement)
			}

			if err := tx.Rollback(); err != nil {
				t.Fatal(err)
			}

			if err := mock.ExpectationsWereMet(); err != nil {
				t.Fatal(err)
			}
		})
	}
}
func TestRecurringDealFlowAgreementPersistence(t *testing.T) {
	databaseErr := errors.New("forced agreement failure")

	cases := []struct {
		name  string
		stage string
		want  error
	}{
		{"ordinary_occurrence", "nil", nil},
		{"invalid_booking", "booking", ErrInvalidInput},
		{"invalid_terms", "invalid", ErrInvalidRateAgreement},
		{"fresh_mutual_approval_required", "success", nil},
		{"duplicate_agreement_denied", "duplicate", databaseErr},
		{"database_failure", "error", databaseErr},
		{"zero_rows_denied", "zero", ErrBookingConflict},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			db, mock, err := sqlmock.New()
			if err != nil {
				t.Fatal(err)
			}
			defer db.Close()

			bookingID := uint(101)

			agreement := &UpsertRateAgreementRequest{
				AmountPence:   2000,
				Currency:      "GBP",
				RateType:      "hourly",
				PaymentMethod: "cash",
			}

			mock.ExpectBegin()

			switch tc.stage {
			case "nil":
				agreement = nil
			case "booking":
				bookingID = 0
			case "invalid":
				agreement.AmountPence = 0
			default:
				query := mock.ExpectExec(
					`INSERT INTO booking_rate_agreements .*VALUES \(\$1, \$2, \$3, \$4, \$5, 1, NULL, NULL, NOW\(\), NOW\(\)\)`,
				).WithArgs(
					bookingID, int64(2000),
					"GBP", "hourly", "cash",
				)

				switch tc.stage {
				case "duplicate", "error":
					query.WillReturnError(databaseErr)
				case "zero":
					query.WillReturnResult(sqlmock.NewResult(0, 0))
				default:
					query.WillReturnResult(sqlmock.NewResult(1, 1))
				}
			}

			mock.ExpectRollback()

			tx, err := db.Begin()
			if err != nil {
				t.Fatal(err)
			}

			err = persistRecurringDealFlowAgreement(
				context.Background(), tx, bookingID, agreement,
			)

			if !errors.Is(err, tc.want) {
				t.Fatalf("expected %v, got %v", tc.want, err)
			}

			if err := tx.Rollback(); err != nil {
				t.Fatal(err)
			}

			if err := mock.ExpectationsWereMet(); err != nil {
				t.Fatal(err)
			}
		})
	}
}
