package bookings

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/DATA-DOG/go-sqlmock"
)

func TestFinalBookingTransactionFailures(t *testing.T) {
	databaseErr := errors.New("transaction database failure")

	tests := []struct {
		name      string
		recurring bool
		stage     string
	}{
		{"scheduled_advisory_failure", false, "advisory"},
		{"recurring_advisory_failure", true, "advisory"},
		{"recurring_occurrence_failure", true, "occurrence"},
		{"recurring_commit_failure", true, "commit"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			db, mock, err := sqlmock.New()
			if err != nil {
				t.Fatal(err)
			}
			defer db.Close()

			ctx := context.Background()
			start := time.Now().UTC().Add(48 * time.Hour)
			end := start.Add(2 * time.Hour)

			companyID := uint(25)
			propertyID := uint(40)

			booking := &Booking{
				JobID:           10,
				ClientID:        5,
				CleanerID:       30,
				HiringCompanyID: &companyID,
				PropertyID:      &propertyID,
				Status:          "pending",
				ScheduledAt:     &start,
				ScheduledEndAt:  &end,
			}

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

			mock.ExpectBegin()

			if !tt.recurring {
				expectDealFlowJobLock(mock, booking)
			}

			advisory := mock.ExpectExec(
				`SELECT pg_advisory_xact_lock\(\$1, \$2\)`,
			).WithArgs(int64(203), int64(30))

			if tt.stage == "advisory" {
				advisory.WillReturnError(databaseErr)
				mock.ExpectRollback()
			} else {
				advisory.WillReturnResult(
					sqlmock.NewResult(0, 0),
				)

				expectBookingSecurityLocks(mock, booking)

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

				now := time.Now().UTC()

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
				).WillReturnRows(
					sqlmock.NewRows([]string{
						"id", "created_at", "updated_at",
					}).AddRow(100, now, now),
				)

				occurrence := mock.ExpectQuery(
					`INSERT INTO bookings`,
				).WithArgs(
					params.JobID,
					params.ApplicationID,
					params.ClientID,
					params.CleanerID,
					params.HiringCompanyID,
					uint(100),
					start,
					end,
					params.PropertyID,
				)

				if tt.stage == "occurrence" {
					occurrence.WillReturnError(databaseErr)
					mock.ExpectRollback()
				} else {
					occurrence.WillReturnRows(
						sqlmock.NewRows(
							[]string{"id"},
						).AddRow(101),
					)

					mock.ExpectCommit().
						WillReturnError(databaseErr)
				}
			}

			if tt.recurring {
				repo := NewSQLRecurringBookingRepository(db)

				result, err := repo.CreateSeriesWithBookings(
					ctx, params,
				)

				if result != nil || !errors.Is(err, databaseErr) {
					t.Fatalf(
						"expected nil result and database error, got %+v / %v",
						result, err,
					)
				}
			} else {
				repo := NewSQLRepository(db)

				err := repo.CreateScheduled(ctx, booking, 30)

				if !errors.Is(err, databaseErr) {
					t.Fatalf("expected database error, got %v", err)
				}

				if booking.ID != 0 ||
					!booking.CreatedAt.IsZero() ||
					!booking.UpdatedAt.IsZero() {
					t.Fatal("failed transaction exposed persisted fields")
				}
			}

			if err := mock.ExpectationsWereMet(); err != nil {
				t.Fatal(err)
			}
		})
	}
}
