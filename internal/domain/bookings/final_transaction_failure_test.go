package bookings

import (
	"context"
	"database/sql"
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

				if tt.recurring {
					expectDealFlowJobLock(mock, booking)
				}

				if tt.recurring {
					expectFinalRecurringSecurityLocks(mock, booking)
					expectFinalRecurringProvenance(mock, booking)
				} else {
					expectBookingSecurityLocks(mock, booking)
				}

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

func expectFinalRecurringSecurityLocks(
	mock sqlmock.Sqlmock,
	booking *Booking,
) {

	first := booking.ClientID
	second := booking.CleanerID

	if first > second {
		first, second = second, first
	}

	mock.ExpectQuery(
		`SELECT id\s+FROM users\s+WHERE id = \$1\s+AND account_status = 'active'\s+FOR SHARE`,
	).WithArgs(first).
		WillReturnRows(
			sqlmock.NewRows([]string{"id"}).AddRow(first),
		)

	if second != first {
		mock.ExpectQuery(
			`SELECT id\s+FROM users\s+WHERE id = \$1\s+AND account_status = 'active'\s+FOR SHARE`,
		).WithArgs(second).
			WillReturnRows(
				sqlmock.NewRows([]string{"id"}).AddRow(second),
			)
	}

	if booking.HiringCompanyID != nil {
		mock.ExpectQuery(
			`SELECT owner_id\s+FROM companies\s+WHERE id = \$1\s+FOR SHARE`,
		).WithArgs(*booking.HiringCompanyID).
			WillReturnRows(
				sqlmock.NewRows(
					[]string{"owner_id"},
				).AddRow(booking.ClientID),
			)

		mock.ExpectQuery(
			`SELECT role, status\s+FROM company_members\s+WHERE company_id = \$1\s+AND user_id = \$2\s+FOR SHARE`,
		).WithArgs(
			*booking.HiringCompanyID,
			booking.ClientID,
		).WillReturnRows(
			sqlmock.NewRows(
				[]string{"role", "status"},
			).AddRow("owner", "active"),
		)
	}

	if booking.PropertyID != nil {
		mock.ExpectQuery(
			`SELECT owner_user_id,\s+company_id,\s+is_active\s+FROM property_profiles\s+WHERE id = \$1\s+FOR SHARE`,
		).WithArgs(*booking.PropertyID).
			WillReturnRows(
				sqlmock.NewRows(
					[]string{
						"owner_user_id",
						"company_id",
						"is_active",
					},
				).AddRow(
					booking.ClientID,
					booking.HiringCompanyID,
					true,
				),
			)
	}

	mock.ExpectQuery(
		`SELECT id\s+FROM users\s+WHERE id = \$1\s+AND account_status = 'active'\s+FOR SHARE`,
	).WithArgs(booking.ClientID).WillReturnRows(
		sqlmock.NewRows([]string{"id"}).AddRow(booking.ClientID),
	)

	mock.ExpectQuery(
		`SELECT sp.id\s+FROM user_subscriptions`,
	).WithArgs(booking.ClientID).WillReturnRows(
		sqlmock.NewRows([]string{"id"}).AddRow(1),
	)

	mock.ExpectQuery(
		`SELECT client_id, company_id, property_id\s+FROM jobs\s+WHERE id = \$1\s+FOR SHARE`,
	).WithArgs(booking.JobID).
		WillReturnRows(
			sqlmock.NewRows(
				[]string{
					"client_id",
					"company_id",
					"property_id",
				},
			).AddRow(
				booking.ClientID,
				booking.HiringCompanyID,
				booking.PropertyID,
			),
		)
}

func expectFinalRecurringProvenance(mock sqlmock.Sqlmock, booking *Booking) {
	mock.ExpectQuery(
		`SELECT client_id FROM jobs WHERE id = \$1 FOR SHARE`,
	).WithArgs(booking.JobID).WillReturnRows(
		sqlmock.NewRows([]string{"client_id"}).AddRow(booking.ClientID),
	)

	if booking.ApplicationID != nil {
		mock.ExpectQuery(
			`SELECT id FROM applications WHERE id = \$1 AND job_id = \$2 AND cleaner_id = \$3 FOR SHARE`,
		).WithArgs(
			*booking.ApplicationID,
			booking.JobID,
			booking.CleanerID,
		).WillReturnRows(
			sqlmock.NewRows([]string{"id"}).AddRow(*booking.ApplicationID),
		)

		mock.ExpectQuery(
			`SELECT a.talent_pool_entry_id, j.company_id, j.client_id, a.cleaner_id FROM applications a JOIN jobs j ON j.id = a.job_id WHERE a.id = \$1 FOR SHARE OF a,j`,
		).WithArgs(*booking.ApplicationID).WillReturnRows(
			sqlmock.NewRows([]string{
				"talent_pool_entry_id", "company_id", "client_id", "cleaner_id",
			}).AddRow(nil, nil, booking.ClientID, booking.CleanerID),
		)
	} else {
		mock.ExpectQuery(
			`SELECT id FROM applications WHERE job_id = \$1 AND cleaner_id = \$2 AND talent_pool_entry_id IS NOT NULL ORDER BY id LIMIT 1 FOR SHARE`,
		).WithArgs(booking.JobID, booking.CleanerID).
			WillReturnError(sql.ErrNoRows)

		mock.ExpectQuery(
			`SELECT id FROM job_invitations WHERE job_id = \$1 AND cleaner_id = \$2 AND talent_pool_entry_id IS NOT NULL ORDER BY id LIMIT 1 FOR SHARE`,
		).WithArgs(booking.JobID, booking.CleanerID).
			WillReturnError(sql.ErrNoRows)
	}

	mock.ExpectQuery(
		`SELECT n.id, n.application_id, n.status, n.booking_id`,
	).WithArgs(
		booking.JobID,
		booking.CleanerID,
		booking.ClientID,
	).WillReturnError(sql.ErrNoRows)
}
