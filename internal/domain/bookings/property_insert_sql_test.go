package bookings

import (
	"context"
	"regexp"
	"testing"
	"time"

	"github.com/DATA-DOG/go-sqlmock"
)

func TestSQLRepository_BookingPropertyInsert(t *testing.T) {
	propertyID := uint(40)
	companyID := uint(25)
	applicationID := uint(15)

	insertQuery := regexp.QuoteMeta(`
        INSERT INTO bookings (
            job_id,
            property_id,
            application_id,
            client_id,
            cleaner_id,
            hiring_company_id,
            provider_company_id,
            status,
            scheduled_at,
            scheduled_end_at,
            created_at,
            updated_at
        )
        VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, $11)
        RETURNING id, created_at, updated_at
    `)

	tests := []struct {
		name       string
		propertyID *uint
		companyID  *uint
	}{
		{
			name:       "personal_property",
			propertyID: &propertyID,
		},
		{
			name:       "company_property",
			propertyID: &propertyID,
			companyID:  &companyID,
		},
		{
			name: "legacy_personal_booking",
		},
		{
			name:      "legacy_company_booking",
			companyID: &companyID,
		},
	}

	for _, scheduled := range []bool{false, true} {
		mode := "unscheduled"

		if scheduled {
			mode = "scheduled"
		}

		t.Run(mode, func(t *testing.T) {
			for _, tt := range tests {
				t.Run(tt.name, func(t *testing.T) {
					repo, mock, _ := newRepositoryMock(t)

					ctx := context.Background()
					now := time.Now().UTC().Truncate(time.Second)

					booking := &Booking{
						JobID:           10,
						PropertyID:      tt.propertyID,
						ApplicationID:   &applicationID,
						ClientID:        5,
						CleanerID:       30,
						HiringCompanyID: tt.companyID,
						Status:          "pending",
					}

					bufferMinutes := 30

					if scheduled {
						start := now.Add(48 * time.Hour)
						end := start.Add(2 * time.Hour)

						booking.ScheduledAt = &start
						booking.ScheduledEndAt = &end

						mock.ExpectBegin()

						expectDealFlowJobLock(mock, booking)
						mock.ExpectExec(
							regexp.QuoteMeta(
								"SELECT pg_advisory_xact_lock($1, $2)",
							),
						).
							WithArgs(int64(203), int64(30)).
							WillReturnResult(sqlmock.NewResult(0, 1))

						expectBookingSecurityLocks(mock, booking)
						mock.ExpectQuery(
							`SELECT EXISTS\s*\(.*FROM bookings.*\)`,
						).
							WithArgs(
								booking.CleanerID,
								start.Add(-30*time.Minute),
								end.Add(30*time.Minute),
							).
							WillReturnRows(
								sqlmock.NewRows(
									[]string{"exists"},
								).AddRow(false),
							)
					}

					if !scheduled {
						expectOrdinaryBookingSecurity(mock, booking)
					}
					mock.ExpectQuery(insertQuery).
						WithArgs(
							booking.JobID,
							tt.propertyID,
							booking.ApplicationID,
							booking.ClientID,
							booking.CleanerID,
							tt.companyID,
							booking.ProviderCompanyID,
							booking.Status,
							booking.ScheduledAt,
							booking.ScheduledEndAt,
							sqlmock.AnyArg(),
						).
						WillReturnRows(
							sqlmock.NewRows(
								[]string{
									"id",
									"created_at",
									"updated_at",
								},
							).AddRow(100, now, now),
						)

					expectNoDealFlowAgreement(mock, booking)

					var err error

					if scheduled {
						mock.ExpectCommit()

						err = repo.CreateScheduled(
							ctx,
							booking,
							bufferMinutes,
						)
					} else {
						mock.ExpectCommit()
						err = repo.Create(ctx, booking)
					}

					if err != nil {
						t.Fatalf("unexpected INSERT error: %v", err)
					}

					if booking.ID != 100 {
						t.Fatalf(
							"expected booking ID 100, got %d",
							booking.ID,
						)
					}

					if !booking.CreatedAt.Equal(now) ||
						!booking.UpdatedAt.Equal(now) {
						t.Fatal("incorrect returned timestamps")
					}

					if !equalBookingAttributionID(
						booking.PropertyID,
						tt.propertyID,
					) {
						t.Fatal("incorrect property association")
					}

					if !equalBookingAttributionID(
						booking.HiringCompanyID,
						tt.companyID,
					) {
						t.Fatal("incorrect company association")
					}

					if err := mock.ExpectationsWereMet(); err != nil {
						t.Fatalf(
							"unmet SQL expectations: %v",
							err,
						)
					}
				})
			}
		})
	}
}
