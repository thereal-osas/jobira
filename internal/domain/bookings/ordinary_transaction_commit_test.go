package bookings

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/DATA-DOG/go-sqlmock"
)

func TestOrdinaryBookingTransactionCommit(t *testing.T) {
	commitErr := errors.New("transaction commit failed")
	companyID := uint(25)
	propertyID := uint(40)

	tests := []struct {
		name     string
		company  *uint
		property *uint
		fail     bool
	}{
		{
			name: "legacy_personal_commit_success",
		},
		{
			name: "legacy_personal_commit_failure",
			fail: true,
		},
		{
			name:     "company_property_commit_success",
			company:  &companyID,
			property: &propertyID,
		},
		{
			name:     "company_property_commit_failure",
			company:  &companyID,
			property: &propertyID,
			fail:     true,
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
			ctx := context.Background()

			booking := &Booking{
				JobID:           10,
				ClientID:        5,
				CleanerID:       30,
				HiringCompanyID: tt.company,
				PropertyID:      tt.property,
				Status:          "pending",
			}

			now := time.Now().UTC().Truncate(
				time.Microsecond,
			)

			expectOrdinaryBookingSecurity(
				mock,
				booking,
			)

			mock.ExpectQuery(
				`INSERT INTO bookings`,
			).WithArgs(
				booking.JobID,
				booking.PropertyID,
				booking.ApplicationID,
				booking.ClientID,
				booking.CleanerID,
				booking.HiringCompanyID,
				booking.ProviderCompanyID,
				booking.Status,
				booking.ScheduledAt,
				booking.ScheduledEndAt,
				sqlmock.AnyArg(),
			).WillReturnRows(
				sqlmock.NewRows(
					[]string{
						"id",
						"created_at",
						"updated_at",
					},
				).AddRow(100, now, now),
			)

			if tt.fail {
				expectNoDealFlowAgreement(mock, booking)
				mock.ExpectCommit().
					WillReturnError(commitErr)
			} else {
				expectNoDealFlowAgreement(mock, booking)
				mock.ExpectCommit()
			}

			err = repo.Create(ctx, booking)

			if tt.fail {
				if !errors.Is(err, commitErr) {
					t.Fatalf(
						"expected commit error, got %v",
						err,
					)
				}

				if booking.ID != 0 {
					t.Fatal(
						"uncommitted booking exposed an ID",
					)
				}

				if !booking.CreatedAt.IsZero() ||
					!booking.UpdatedAt.IsZero() {
					t.Fatal(
						"uncommitted booking exposed timestamps",
					)
				}
			} else {
				if err != nil {
					t.Fatal(err)
				}

				if booking.ID != 100 {
					t.Fatalf(
						"incorrect committed ID: %d",
						booking.ID,
					)
				}

				if !booking.CreatedAt.Equal(now) ||
					!booking.UpdatedAt.Equal(now) {
					t.Fatal(
						"incorrect committed timestamps",
					)
				}
			}

			if err := mock.ExpectationsWereMet(); err != nil {
				t.Fatal(err)
			}
		})
	}
}
