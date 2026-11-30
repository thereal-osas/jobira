package bookings

import (
	"context"
	"database/sql"
	"database/sql/driver"
	"errors"
	"testing"
	"time"

	"github.com/DATA-DOG/go-sqlmock"
)

func TestSQLRepository_BookingPropertyRetrieval(t *testing.T) {
	propertyID := uint(40)
	companyID := uint(25)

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

	query := `SELECT\s+id,\s*job_id,\s*property_id,\s*application_id,\s*client_id,\s*cleaner_id,\s*hiring_company_id,\s*provider_company_id,.*FROM bookings\s+WHERE id = \$1\s+LIMIT 1`

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			repo, mock, _ := newRepositoryMock(t)

			now := time.Now().UTC().Truncate(time.Second)

			rows := sqlmock.NewRows(
				listBookingColumnNames(),
			).AddRow(
				100,
				10,
				tt.propertyID,
				15,
				20,
				30,
				tt.companyID,
				nil,
				"confirmed",
				now,
				now.Add(2*time.Hour),
				nil,
				nil,
				nil,
				nil,
				"",
				nil,
				"none",
				nil,
				nil,
				"",
				"",
				nil,
				nil,
				nil,
				"",
				nil,
				"",
				"",
				false,
				nil,
				nil,
				now,
				now,
			)

			mock.ExpectQuery(query).
				WithArgs(uint(100)).
				WillReturnRows(rows)

			booking, err := repo.GetByID(
				context.Background(),
				100,
			)

			if err != nil {
				t.Fatalf("unexpected retrieval error: %v", err)
			}

			if booking == nil {
				t.Fatal("expected booking")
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
				t.Fatal("incorrect hiring company association")
			}

			if booking.ProviderCompanyID != nil {
				t.Fatal("unexpected provider company")
			}

			if booking.ID != 100 ||
				booking.JobID != 10 ||
				booking.ClientID != 20 ||
				booking.CleanerID != 30 {
				t.Fatal("booking identity mapping changed")
			}

			if booking.ApplicationID == nil ||
				*booking.ApplicationID != 15 {
				t.Fatal("application mapping changed")
			}

			if booking.Status != "confirmed" {
				t.Fatal("booking status changed")
			}

			if booking.ScheduledAt == nil ||
				!booking.ScheduledAt.Equal(now) {
				t.Fatal("scheduled start mapping changed")
			}

			if booking.ScheduledEndAt == nil ||
				!booking.ScheduledEndAt.Equal(
					now.Add(2*time.Hour),
				) {
				t.Fatal("scheduled end mapping changed")
			}

			if !booking.CreatedAt.Equal(now) ||
				!booking.UpdatedAt.Equal(now) {
				t.Fatal("booking timestamps changed")
			}

			if err := mock.ExpectationsWereMet(); err != nil {
				t.Fatal(err)
			}
		})
	}

	t.Run("not_found", func(t *testing.T) {
		repo, mock, _ := newRepositoryMock(t)

		mock.ExpectQuery(query).
			WithArgs(uint(999)).
			WillReturnError(sql.ErrNoRows)

		booking, err := repo.GetByID(
			context.Background(),
			999,
		)

		if booking != nil ||
			!errors.Is(err, ErrBookingNotFound) {
			t.Fatalf("unexpected not-found result: %v", err)
		}

		if err := mock.ExpectationsWereMet(); err != nil {
			t.Fatal(err)
		}
	})

	t.Run("database_error", func(t *testing.T) {
		repo, mock, _ := newRepositoryMock(t)

		expected := errors.New("property retrieval database error")

		mock.ExpectQuery(query).
			WithArgs(uint(100)).
			WillReturnError(expected)

		booking, err := repo.GetByID(
			context.Background(),
			100,
		)

		if booking != nil || !errors.Is(err, expected) {
			t.Fatalf("unexpected database error result: %v", err)
		}

		if err := mock.ExpectationsWereMet(); err != nil {
			t.Fatal(err)
		}
	})

	invalidValues := []struct {
		name  string
		value driver.Value
	}{
		{
			name:  "invalid_property_value",
			value: "invalid-property",
		},
		{
			name:  "negative_property_value",
			value: int64(-1),
		},
	}

	for _, tt := range invalidValues {
		t.Run(tt.name, func(t *testing.T) {
			repo, mock, _ := newRepositoryMock(t)

			now := time.Now().UTC()

			rows := sqlmock.NewRows(
				listBookingColumnNames(),
			).AddRow(
				100,
				10,
				tt.value,
				15,
				20,
				30,
				nil,
				nil,
				"confirmed",
				now,
				now.Add(2*time.Hour),
				nil,
				nil,
				nil,
				nil,
				"",
				nil,
				"none",
				nil,
				nil,
				"",
				"",
				nil,
				nil,
				nil,
				"",
				nil,
				"",
				"",
				false,
				nil,
				nil,
				now,
				now,
			)

			mock.ExpectQuery(query).
				WithArgs(uint(100)).
				WillReturnRows(rows)

			booking, err := repo.GetByID(
				context.Background(),
				100,
			)

			if err == nil {
				t.Fatal("expected invalid property scan error")
			}

			if booking != nil {
				t.Fatal("invalid property returned a booking")
			}

			if err := mock.ExpectationsWereMet(); err != nil {
				t.Fatal(err)
			}
		})
	}
}
