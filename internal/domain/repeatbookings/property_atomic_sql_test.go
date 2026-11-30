package repeatbookings

import (
	"context"
	"errors"
	"regexp"
	"testing"
	"time"

	"github.com/DATA-DOG/go-sqlmock"
)

func TestSQLRepository_BookAgain_AtomicPropertyPersistence(t *testing.T) {
	requestError := errors.New("repeat request insert failed")

	tests := []struct {
		name          string
		propertyID    *uint
		companyID     *uint
		applicationID *uint
		buffer        int
		requestError  error
	}{
		{
			name:          "personal_property",
			propertyID:    atomicPropertyID(40),
			applicationID: atomicPropertyID(33),
			buffer:        30,
		},
		{
			name:          "company_property",
			propertyID:    atomicPropertyID(40),
			companyID:     atomicPropertyID(25),
			applicationID: atomicPropertyID(33),
			buffer:        45,
		},
		{
			name:   "legacy_personal",
			buffer: 0,
		},
		{
			name:      "legacy_company",
			companyID: atomicPropertyID(25),
			buffer:    30,
		},
		{
			name:       "personal_property_without_application",
			propertyID: atomicPropertyID(40),
			buffer:     15,
		},
		{
			name:          "company_property_request_failure",
			propertyID:    atomicPropertyID(40),
			companyID:     atomicPropertyID(25),
			applicationID: atomicPropertyID(33),
			buffer:        30,
			requestError:  requestError,
		},
		{
			name:          "personal_property_request_failure",
			propertyID:    atomicPropertyID(40),
			applicationID: atomicPropertyID(33),
			buffer:        30,
			requestError:  requestError,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			db, mock, err := sqlmock.New()
			if err != nil {
				t.Fatal(err)
			}
			defer db.Close()

			start := time.Now().UTC().
				Add(24 * time.Hour).
				Truncate(time.Second)

			end := start.Add(2 * time.Hour)
			now := time.Now().UTC()

			input := BookAgainTransaction{
				OriginalBookingID: 10,
				JobID:             7,
				ClientID:          5,
				CleanerID:         8,
				PropertyID:        tt.propertyID,
				HiringCompanyID:   tt.companyID,
				ApplicationID:     tt.applicationID,
				ScheduledAt:       start,
				ScheduledEndAt:    end,
				BufferMinutes:     tt.buffer,
				Status:            "created",
				Message:           "Please return",
			}

			mock.ExpectBegin()

			expectRepeatScheduleAvailable(
				mock,
				start,
				end,
				tt.buffer,
				tt.propertyID,
				tt.companyID,
				tt.applicationID,
			)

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
                    $1, $2, $3, $4, $5, $6,
                    'pending', $7, $8, $9, $9
                )
                RETURNING id
            `)).
				WithArgs(
					uint(7),
					tt.propertyID,
					tt.applicationID,
					uint(5),
					uint(8),
					tt.companyID,
					start,
					end,
					sqlmock.AnyArg(),
				).
				WillReturnRows(
					sqlmock.NewRows([]string{"id"}).AddRow(100),
				)

			requestQuery := mock.ExpectQuery(regexp.QuoteMeta(`
                INSERT INTO repeat_booking_requests (
                    original_booking_id,
                    new_booking_id,
                    client_id,
                    cleaner_id,
                    job_id,
                    scheduled_at,
                    scheduled_end_at,
                    status,
                    message,
                    created_at,
                    updated_at
                )
                VALUES (
                    $1, $2, $3, $4, $5,
                    $6, $7, $8, $9, $10, $10
                )
                RETURNING id, created_at, updated_at
            `)).
				WithArgs(
					uint(10),
					uint(100),
					uint(5),
					uint(8),
					uint(7),
					start,
					end,
					"created",
					"Please return",
					sqlmock.AnyArg(),
				)

			if tt.requestError != nil {
				requestQuery.WillReturnError(tt.requestError)
				mock.ExpectRollback()
			} else {
				requestQuery.WillReturnRows(
					sqlmock.NewRows([]string{
						"id", "created_at", "updated_at",
					}).AddRow(50, now, now),
				)

				mock.ExpectCommit()
			}

			repo := NewSQLRepository(db)

			result, err := repo.CreateBookAgainTransaction(
				context.Background(),
				input,
			)

			if tt.requestError != nil {
				if result != nil || !errors.Is(err, tt.requestError) {
					t.Fatalf("expected rollback error %v, got %v",
						tt.requestError, err)
				}
			} else {
				if err != nil || result == nil {
					t.Fatalf("expected successful transaction, got %v", err)
				}

				if result.ID != 50 ||
					result.NewBookingID == nil ||
					*result.NewBookingID != 100 ||
					result.OriginalBookingID != 10 ||
					result.ClientID != 5 ||
					result.CleanerID != 8 ||
					result.JobID != 7 ||
					result.Status != "created" ||
					result.Message != "Please return" ||
					result.ScheduledEndAt == nil ||
					!result.ScheduledAt.Equal(start) ||
					!result.ScheduledEndAt.Equal(end) ||
					!result.CreatedAt.Equal(now) ||
					!result.UpdatedAt.Equal(now) {
					t.Fatalf("incorrect persisted request: %+v", result)
				}
			}

			if err := mock.ExpectationsWereMet(); err != nil {
				t.Fatalf("unmet SQL expectations: %v", err)
			}
		})
	}
}
