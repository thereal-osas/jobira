package repeatbookings

import (
	"context"
	"database/sql"
	"errors"
	"regexp"
	"testing"
	"time"

	"github.com/DATA-DOG/go-sqlmock"
)

func TestRepeatBookingTransactionSecurity(t *testing.T) {
	databaseErr := errors.New("database security failure")

	tests := []struct {
		name  string
		stage string
	}{
		{"advisory_lock_failure", "advisory"},
		{"deleted_client", "client_missing"},
		{"client_database_failure", "client_error"},
		{"deleted_cleaner", "cleaner_missing"},
		{"cleaner_database_failure", "cleaner_error"},
		{"deleted_job", "job_missing"},
		{"job_database_failure", "job_error"},
		{"deleted_original_booking", "origin_missing"},
		{"original_booking_database_failure", "origin_error"},
		{"changed_client", "client_changed"},
		{"changed_cleaner", "cleaner_changed"},
		{"changed_job", "job_changed"},
		{"changed_property", "property_changed"},
		{"changed_company", "company_changed"},
		{"changed_application", "application_changed"},
		{"pending_original_booking", "pending"},
		{"cancelled_original_booking", "cancelled"},
		{"confirmed_original_booking", "confirmed"},
		{"in_progress_original_booking", "in_progress"},
		{"empty_original_status", "empty_status"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			db, mock, err := sqlmock.New()
			if err != nil {
				t.Fatal(err)
			}
			defer db.Close()

			start := time.Now().UTC().Add(48 * time.Hour)

			input := BookAgainTransaction{
				OriginalBookingID: 10,
				ClientID:          5,
				CleanerID:         8,
				JobID:             7,
				ScheduledAt:       start,
				ScheduledEndAt:    start.Add(2 * time.Hour),
				BufferMinutes:     30,
				Status:            "created",
			}

			wantErr := error(ErrForbidden)
			proceed := true

			mock.ExpectBegin()

			advisory := mock.ExpectExec(
				regexp.QuoteMeta(
					"SELECT pg_advisory_xact_lock($1, $2)",
				),
			).WithArgs(int64(203), int64(8))

			if tt.stage == "advisory" {
				advisory.WillReturnError(databaseErr)
				wantErr = databaseErr
				proceed = false
			} else {
				advisory.WillReturnResult(
					sqlmock.NewResult(0, 1),
				)
			}

			participants := []struct {
				id   uint
				name string
			}{
				{5, "client"},
				{8, "cleaner"},
			}

			for _, participant := range participants {
				if !proceed {
					break
				}

				query := mock.ExpectQuery(
					regexp.QuoteMeta(
						"SELECT id FROM users WHERE id = $1 AND account_status = 'active' FOR SHARE",
					),
				).WithArgs(participant.id)

				switch tt.stage {
				case participant.name + "_missing":
					query.WillReturnError(sql.ErrNoRows)
					proceed = false

				case participant.name + "_error":
					query.WillReturnError(databaseErr)
					wantErr = databaseErr
					proceed = false

				default:
					query.WillReturnRows(
						sqlmock.NewRows(
							[]string{"id"},
						).AddRow(participant.id),
					)
				}
			}

			if proceed {
				query := mock.ExpectQuery(
					regexp.QuoteMeta(
						"SELECT id FROM jobs WHERE id = $1 FOR KEY SHARE",
					),
				).WithArgs(uint(7))

				switch tt.stage {
				case "job_missing":
					query.WillReturnError(sql.ErrNoRows)
					proceed = false

				case "job_error":
					query.WillReturnError(databaseErr)
					wantErr = databaseErr
					proceed = false

				default:
					query.WillReturnRows(
						sqlmock.NewRows(
							[]string{"id"},
						).AddRow(7),
					)
				}
			}

			if proceed {
				query := mock.ExpectQuery(
					regexp.QuoteMeta(`
                        SELECT
                            client_id,
                            cleaner_id,
                            job_id,
                            property_id,
                            hiring_company_id,
                            application_id,
                            status
                        FROM bookings
                        WHERE id = $1
                        FOR SHARE
                    `),
				).WithArgs(uint(10))

				switch tt.stage {
				case "origin_missing":
					query.WillReturnError(sql.ErrNoRows)

				case "origin_error":
					query.WillReturnError(databaseErr)
					wantErr = databaseErr

				default:
					clientID := 5
					cleanerID := 8
					jobID := 7

					var propertyID, companyID, applicationID *uint

					status := "completed"
					changedID := uint(99)

					switch tt.stage {
					case "client_changed":
						clientID = 99

					case "cleaner_changed":
						cleanerID = 99

					case "job_changed":
						jobID = 99

					case "property_changed":
						propertyID = &changedID

					case "company_changed":
						companyID = &changedID

					case "application_changed":
						applicationID = &changedID

					case "empty_status":
						status = ""

					default:
						status = tt.stage
					}

					query.WillReturnRows(
						sqlmock.NewRows([]string{
							"client_id",
							"cleaner_id",
							"job_id",
							"property_id",
							"hiring_company_id",
							"application_id",
							"status",
						}).AddRow(
							clientID,
							cleanerID,
							jobID,
							propertyID,
							companyID,
							applicationID,
							status,
						),
					)
				}
			}

			// No conflict query or INSERT is permitted.
			mock.ExpectRollback()

			repo := NewSQLRepository(db)

			result, err := repo.CreateBookAgainTransaction(
				context.Background(),
				input,
			)

			if result != nil || !errors.Is(err, wantErr) {
				t.Fatalf(
					"expected nil result and %v, got %+v / %v",
					wantErr,
					result,
					err,
				)
			}

			if err := mock.ExpectationsWereMet(); err != nil {
				t.Fatalf("unmet security expectations: %v", err)
			}
		})
	}
}
