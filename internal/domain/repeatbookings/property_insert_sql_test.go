package repeatbookings

import (
	"context"
	"regexp"
	"testing"
	"time"

	"github.com/DATA-DOG/go-sqlmock"
)

func TestSQLRepository_CreateRepeatBookings_PropertyAttribution(t *testing.T) {
	propertyID := uint(40)
	companyID := uint(25)
	applicationID := uint(33)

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

	scheduledAt := time.Date(
		2027, time.January, 10,
		10, 0, 0, 0, time.UTC,
	)

	scheduledEndAt := scheduledAt.Add(
		2 * time.Hour,
	)

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			db, mock, err := sqlmock.New()
			if err != nil {
				t.Fatal(err)
			}
			defer db.Close()

			repo := NewSQLRepository(db)

			mock.ExpectQuery(regexp.QuoteMeta(`
                INSERT INTO bookings (
                    job_id,
                    property_id,
                    application_id,
                    client_id,
                    cleaner_id,
                    hiring_company_id,
                    status,
                    scheduled_at,
                    scheduled_end_at,
                    created_at,
                    updated_at
                )
                VALUES (
                    $1,
                    $2,
                    $3,
                    $4,
                    $5,
                    $6,
                    'pending',
                    $7,
                    $8,
                    $9,
                    $9
                )
                RETURNING id
            `)).
				WithArgs(
					uint(7),
					tt.propertyID,
					applicationID,
					uint(5),
					uint(8),
					tt.companyID,
					scheduledAt,
					scheduledEndAt,
					sqlmock.AnyArg(),
				).
				WillReturnRows(
					sqlmock.NewRows([]string{"id"}).
						AddRow(100),
				)

			booking := &BookingSnapshot{
				ID:              10,
				JobID:           7,
				PropertyID:      tt.propertyID,
				ApplicationID:   &applicationID,
				ClientID:        5,
				CleanerID:       8,
				HiringCompanyID: tt.companyID,
				Status:          "closed",
			}

			newBookingID, err := repo.CreateRepeatBookings(
				context.Background(),
				booking,
				scheduledAt,
				scheduledEndAt,
			)

			if err != nil {
				t.Fatalf("unexpected error: %v", err)
			}

			if newBookingID != 100 {
				t.Fatalf(
					"expected booking ID 100, got %d",
					newBookingID,
				)
			}

			if booking.ID != 10 ||
				booking.Status != "closed" {
				t.Fatal("original booking was modified")
			}

			if booking.PropertyID != tt.propertyID ||
				booking.HiringCompanyID != tt.companyID {
				t.Fatal("original attribution was modified")
			}

			if propertyID != 40 || companyID != 25 {
				t.Fatal("original attribution values were modified")
			}

			if err := mock.ExpectationsWereMet(); err != nil {
				t.Fatalf("unmet expectations: %v", err)
			}
		})
	}
}
