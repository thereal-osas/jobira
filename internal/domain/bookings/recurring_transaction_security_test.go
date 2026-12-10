package bookings

import (
	"context"
	"database/sql"
	"errors"
	"testing"
	"time"

	"github.com/DATA-DOG/go-sqlmock"
)

func TestRecurringBookingTransactionSecurity(t *testing.T) {
	companyID := uint(25)
	propertyID := uint(40)
	databaseErr := errors.New("database unavailable")

	tests := []struct {
		name  string
		stage string
	}{
		{"transaction_begin_failure", "begin_error"},
		{"deleted_client", "client_missing"},
		{"client_database_failure", "client_error"},
		{"deleted_cleaner", "cleaner_missing"},
		{"cleaner_database_failure", "cleaner_error"},
		{"deleted_job", "job_missing"},
		{"job_database_failure", "job_error"},
		{"changed_job_owner", "job_owner"},
		{"changed_job_company", "job_company"},
		{"changed_job_property", "job_property"},
		{"deleted_company", "company_missing"},
		{"company_database_failure", "company_error"},
		{"removed_membership", "member_missing"},
		{"membership_database_failure", "member_error"},
		{"demoted_company_manager", "member_role"},
		{"inactive_company_manager", "member_status"},
		{"deleted_property", "property_missing"},
		{"deactivated_property", "property_inactive"},
		{"property_database_failure", "property_error"},
		{"series_insert_failure", "insert_error"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			db, mock, err := sqlmock.New()
			if err != nil {
				t.Fatal(err)
			}
			defer db.Close()

			ctx := context.Background()
			repo := NewSQLRecurringBookingRepository(db)

			booking := &Booking{
				JobID:           10,
				ClientID:        5,
				CleanerID:       30,
				HiringCompanyID: &companyID,
				PropertyID:      &propertyID,
				Status:          "pending",
			}

			start := time.Now().Add(48 * time.Hour)
			end := start.Add(2 * time.Hour)

			booking.ScheduledAt = &start
			booking.ScheduledEndAt = &end

			params := CreateRecurringSeriesParams{
				ClientID:        booking.ClientID,
				CleanerID:       booking.CleanerID,
				JobID:           booking.JobID,
				PropertyID:      booking.PropertyID,
				HiringCompanyID: booking.HiringCompanyID,
				Frequency:       "weekly",
				Timezone:        "UTC",
				LocalStartTime:  start.Format("15:04"),
				DurationMinutes: 120,
				StartsOn:        start.Format("2006-01-02"),
				EndsOn:          start.Format("2006-01-02"),
				BufferMinutes:   30,
				Slots: []RecurringScheduleSlot{
					{StartAt: start, EndAt: end},
				},
			}

			wantErr := error(ErrForbidden)
			proceed := true

			if tt.stage == "begin_error" {
				mock.ExpectBegin().
					WillReturnError(databaseErr)

				wantErr = databaseErr
				proceed = false
			} else {
				mock.ExpectBegin()
			}

			if proceed {
				mock.ExpectExec(
					`SELECT pg_advisory_xact_lock\(\$1, \$2\)`,
				).WithArgs(
					int64(203),
					int64(booking.CleanerID),
				).WillReturnResult(
					sqlmock.NewResult(0, 0),
				)
			}

			// Lock booking participants first.

			if proceed {
				participants := []struct {
					id   uint
					name string
				}{
					{booking.ClientID, "client"},
					{booking.CleanerID, "cleaner"},
				}

				for _, participant := range participants {
					query := mock.ExpectQuery(
						`SELECT id\s+FROM users\s+WHERE id = \$1\s+FOR KEY SHARE`,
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

					if !proceed {
						break
					}
				}
			}

			// Lock the company.

			if proceed {
				query := mock.ExpectQuery(
					`SELECT owner_id\s+FROM companies\s+WHERE id = \$1\s+FOR SHARE`,
				).WithArgs(companyID)

				switch tt.stage {
				case "company_missing":
					query.WillReturnError(sql.ErrNoRows)
					proceed = false

				case "company_error":
					query.WillReturnError(databaseErr)
					wantErr = databaseErr
					proceed = false

				default:
					query.WillReturnRows(
						sqlmock.NewRows(
							[]string{"owner_id"},
						).AddRow(5),
					)
				}
			}

			// Revalidate company membership.

			if proceed {
				query := mock.ExpectQuery(
					`SELECT role, status\s+FROM company_members\s+WHERE company_id = \$1\s+AND user_id = \$2\s+FOR SHARE`,
				).WithArgs(companyID, booking.ClientID)

				switch tt.stage {
				case "member_missing":
					query.WillReturnError(sql.ErrNoRows)
					proceed = false

				case "member_error":
					query.WillReturnError(databaseErr)
					wantErr = databaseErr
					proceed = false

				default:
					role := "owner"
					status := "active"

					if tt.stage == "member_role" {
						role = "cleaner"
						proceed = false
					}

					if tt.stage == "member_status" {
						status = "inactive"
						proceed = false
					}

					query.WillReturnRows(
						sqlmock.NewRows(
							[]string{"role", "status"},
						).AddRow(role, status),
					)
				}
			}

			// Lock and revalidate the property.

			if proceed {
				query := mock.ExpectQuery(
					`SELECT owner_user_id,\s+company_id,\s+is_active\s+FROM property_profiles\s+WHERE id = \$1\s+FOR SHARE`,
				).WithArgs(propertyID)

				switch tt.stage {
				case "property_missing":
					query.WillReturnError(sql.ErrNoRows)
					proceed = false

				case "property_error":
					query.WillReturnError(databaseErr)
					wantErr = databaseErr
					proceed = false

				default:
					active := tt.stage != "property_inactive"

					query.WillReturnRows(
						sqlmock.NewRows(
							[]string{
								"owner_user_id",
								"company_id",
								"is_active",
							},
						).AddRow(5, companyID, active),
					)

					proceed = active
				}
			}

			// Lock and revalidate job attribution last.

			if proceed {
				query := mock.ExpectQuery(
					`SELECT client_id, company_id, property_id\s+FROM jobs\s+WHERE id = \$1\s+FOR SHARE`,
				).WithArgs(booking.JobID)

				switch tt.stage {
				case "job_missing":
					query.WillReturnError(sql.ErrNoRows)
					proceed = false

				case "job_error":
					query.WillReturnError(databaseErr)
					wantErr = databaseErr
					proceed = false

				default:
					owner := uint(5)
					company := uint(25)
					property := uint(40)

					switch tt.stage {
					case "job_owner":
						owner = 99
						proceed = false

					case "job_company":
						company = 99
						proceed = false

					case "job_property":
						property = 99
						proceed = false
					}

					query.WillReturnRows(
						sqlmock.NewRows(
							[]string{
								"client_id",
								"company_id",
								"property_id",
							},
						).AddRow(owner, company, property),
					)
				}
			}

			if proceed {
				mock.ExpectQuery(
					`SELECT EXISTS\s*\(.*FROM bookings.*\)`,
				).WithArgs(
					booking.CleanerID,
					start.Add(-30*time.Minute),
					end.Add(30*time.Minute),
				).WillReturnRows(
					sqlmock.NewRows(
						[]string{"exists"},
					).AddRow(false),
				)

				if tt.stage != "insert_error" {
					t.Fatal("unexpected INSERT permission")
				}

				mock.ExpectQuery(
					`INSERT INTO booking_recurring_series`,
				).WithArgs(
					params.ClientID,
					params.CleanerID,
					params.JobID,
					params.ApplicationID,
					params.Frequency,
					params.Timezone,
					params.LocalStartTime,
					params.DurationMinutes,
					params.StartsOn,
					params.EndsOn,
					"active",
					params.PropertyID,
				).WillReturnError(databaseErr)

				wantErr = databaseErr
			}

			if tt.stage != "begin_error" {
				mock.ExpectRollback()
			}

			result, err := repo.CreateSeriesWithBookings(ctx, params)

			if !errors.Is(err, wantErr) {
				t.Fatalf(
					"expected %v, got %v",
					wantErr,
					err,
				)
			}

			if result != nil {
				t.Fatal("failed recurring transaction exposed a result")
			}

			if err := mock.ExpectationsWereMet(); err != nil {
				t.Fatal(err)
			}
		})
	}
}
