package repeatbookings

import (
	"context"
	"database/sql"
	"errors"
	"regexp"
	"testing"

	"github.com/DATA-DOG/go-sqlmock"
)

func TestSQLRepository_GetOriginBooking_PropertyAttribution(t *testing.T) {
	tests := []struct {
		name         string
		property     interface{}
		company      interface{}
		wantProperty uint
		wantCompany  uint
		wantError    bool
		notFound     bool
	}{
		{
			name:         "personal_property",
			property:     int64(40),
			wantProperty: 40,
		},
		{
			name:         "company_property",
			property:     int64(40),
			company:      int64(25),
			wantProperty: 40,
			wantCompany:  25,
		},
		{
			name: "legacy_personal_booking",
		},
		{
			name:        "legacy_company_booking",
			company:     int64(25),
			wantCompany: 25,
		},
		{
			name:      "invalid_property_value",
			property:  "invalid",
			wantError: true,
		},
		{
			name:      "negative_property_value",
			property:  int64(-1),
			wantError: true,
		},
		{
			name:      "invalid_company_value",
			company:   "invalid",
			wantError: true,
		},
		{
			name:      "negative_company_value",
			company:   int64(-1),
			wantError: true,
		},
		{
			name:      "original_booking_not_found",
			wantError: true,
			notFound:  true,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			db, mock, err := sqlmock.New()
			if err != nil {
				t.Fatal(err)
			}
			defer db.Close()

			repo := NewSQLRepository(db)

			rows := sqlmock.NewRows([]string{
				"id",
				"job_id",
				"property_id",
				"application_id",
				"client_id",
				"cleaner_id",
				"hiring_company_id",
				"status",
			})

			if !tt.notFound {
				rows.AddRow(
					10,
					7,
					tt.property,
					33,
					5,
					8,
					tt.company,
					"closed",
				)
			}

			mock.ExpectQuery(regexp.QuoteMeta(`
                SELECT
                    id,
                    job_id,
                    property_id,
                    application_id,
                    client_id,
                    cleaner_id,
                    hiring_company_id,
                    status
                FROM bookings
                WHERE id = $1
                LIMIT 1
            `)).
				WithArgs(uint(10)).
				WillReturnRows(rows)

			booking, err := repo.GetOriginBooking(
				context.Background(),
				10,
			)

			if tt.wantError {
				if err == nil {
					t.Fatal("expected retrieval error")
				}
				if booking != nil {
					t.Fatal("expected nil booking after retrieval error")
				}
				if tt.notFound && !errors.Is(err, sql.ErrNoRows) {
					t.Fatalf("expected sql.ErrNoRows, got %v", err)
				}
			} else {
				if err != nil {
					t.Fatalf("unexpected error: %v", err)
				}

				if booking == nil {
					t.Fatal("expected booking")
				}

				if booking.ID != 10 ||
					booking.JobID != 7 ||
					booking.ClientID != 5 ||
					booking.CleanerID != 8 ||
					booking.Status != "closed" {
					t.Fatalf("incorrect booking snapshot: %+v", booking)
				}

				if booking.ApplicationID == nil ||
					*booking.ApplicationID != 33 {
					t.Fatal("application attribution was not preserved")
				}

				if tt.wantProperty == 0 {
					if booking.PropertyID != nil {
						t.Fatal("expected nil property ID")
					}
				} else if booking.PropertyID == nil ||
					*booking.PropertyID != tt.wantProperty {
					t.Fatal("incorrect property attribution")
				}

				if tt.wantCompany == 0 {
					if booking.HiringCompanyID != nil {
						t.Fatal("expected nil hiring company ID")
					}
				} else if booking.HiringCompanyID == nil ||
					*booking.HiringCompanyID != tt.wantCompany {
					t.Fatal("incorrect hiring company attribution")
				}
			}

			if err := mock.ExpectationsWereMet(); err != nil {
				t.Fatal(err)
			}
		})
	}
}
