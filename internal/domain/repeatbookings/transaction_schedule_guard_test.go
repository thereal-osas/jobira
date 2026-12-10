package repeatbookings

import (
	"context"
	"errors"
	"regexp"
	"testing"
	"time"

	"github.com/DATA-DOG/go-sqlmock"
)

const repeatScheduleConflictQuery = `
    SELECT EXISTS (
        SELECT 1
        FROM bookings
        WHERE cleaner_id = $1
          AND status IN ('pending', 'confirmed', 'in_progress')
          AND scheduled_at IS NOT NULL
          AND scheduled_end_at IS NOT NULL
          AND scheduled_at < $3
          AND scheduled_end_at > $2
    )
`

func expectRepeatScheduleLock(mock sqlmock.Sqlmock) *sqlmock.ExpectedExec {
	return mock.ExpectExec(
		regexp.QuoteMeta("SELECT pg_advisory_xact_lock($1, $2)"),
	).WithArgs(int64(203), int64(8))
}

func expectRepeatScheduleConflict(
	mock sqlmock.Sqlmock,
	start time.Time,
	end time.Time,
	bufferMinutes int,
) *sqlmock.ExpectedQuery {
	buffer := time.Duration(bufferMinutes) * time.Minute

	return mock.ExpectQuery(
		regexp.QuoteMeta(repeatScheduleConflictQuery),
	).WithArgs(
		uint(8),
		start.Add(-buffer),
		end.Add(buffer),
	)
}

func expectRepeatScheduleAvailable(
	mock sqlmock.Sqlmock,
	start time.Time,
	end time.Time,
	bufferMinutes int,
	attribution ...*uint,
) {
	expectRepeatScheduleLock(mock).
		WillReturnResult(sqlmock.NewResult(0, 1))

	var propertyID, companyID, applicationID *uint

	if len(attribution) == 3 {
		propertyID = attribution[0]
		companyID = attribution[1]
		applicationID = attribution[2]
	}

	expectRepeatSecurity(
		mock,
		propertyID,
		companyID,
		applicationID,
	)

	expectRepeatScheduleConflict(
		mock, start, end, bufferMinutes,
	).WillReturnRows(
		sqlmock.NewRows([]string{"exists"}).AddRow(false),
	)
}

func validRepeatScheduleTransaction() BookAgainTransaction {
	start := time.Now().Add(24 * time.Hour)

	return BookAgainTransaction{
		OriginalBookingID: 10,
		ClientID:          5,
		CleanerID:         8,
		JobID:             7,
		ScheduledAt:       start,
		ScheduledEndAt:    start.Add(2 * time.Hour),
		BufferMinutes:     30,
		Status:            "created",
	}
}

func TestSQLRepository_BookAgainSchedule_InvalidInput(t *testing.T) {
	tests := []struct {
		name   string
		mutate func(*BookAgainTransaction)
	}{
		{"missing_original_booking", func(v *BookAgainTransaction) {
			v.OriginalBookingID = 0
		}},
		{"missing_client", func(v *BookAgainTransaction) {
			v.ClientID = 0
		}},
		{"missing_cleaner", func(v *BookAgainTransaction) {
			v.CleanerID = 0
		}},
		{"missing_job", func(v *BookAgainTransaction) {
			v.JobID = 0
		}},
		{"missing_start", func(v *BookAgainTransaction) {
			v.ScheduledAt = time.Time{}
		}},
		{"missing_end", func(v *BookAgainTransaction) {
			v.ScheduledEndAt = time.Time{}
		}},
		{"past_start", func(v *BookAgainTransaction) {
			v.ScheduledAt = time.Now().Add(-time.Hour)
		}},
		{"equal_start_and_end", func(v *BookAgainTransaction) {
			v.ScheduledEndAt = v.ScheduledAt
		}},
		{"end_before_start", func(v *BookAgainTransaction) {
			v.ScheduledEndAt = v.ScheduledAt.Add(-time.Hour)
		}},
		{"negative_buffer", func(v *BookAgainTransaction) {
			v.BufferMinutes = -1
		}},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			db, mock, err := sqlmock.New()
			if err != nil {
				t.Fatal(err)
			}
			defer db.Close()

			input := validRepeatScheduleTransaction()
			tt.mutate(&input)

			repo := NewSQLRepository(db)

			request, err := repo.CreateBookAgainTransaction(
				context.Background(), input,
			)

			if request != nil || !errors.Is(err, ErrInvalidInput) {
				t.Fatalf("expected invalid input, got %v, %v", request, err)
			}

			if err := mock.ExpectationsWereMet(); err != nil {
				t.Fatal(err)
			}
		})
	}
}

func TestSQLRepository_BookAgainSchedule_TransactionFailures(t *testing.T) {
	lockErr := errors.New("schedule lock failed")
	queryErr := errors.New("conflict query failed")

	tests := []struct {
		name          string
		buffer        int
		lockError     error
		queryError    error
		conflict      bool
		expectedError error
	}{
		{
			name:          "lock_failure",
			buffer:        30,
			lockError:     lockErr,
			expectedError: lockErr,
		},
		{
			name:          "conflict_query_failure",
			buffer:        30,
			queryError:    queryErr,
			expectedError: queryErr,
		},
		{
			name:          "overlap_without_buffer",
			buffer:        0,
			conflict:      true,
			expectedError: ErrCleanerUnavailable,
		},
		{
			name:          "conflict_with_default_buffer",
			buffer:        30,
			conflict:      true,
			expectedError: ErrCleanerUnavailable,
		},
		{
			name:          "conflict_with_custom_buffer",
			buffer:        60,
			conflict:      true,
			expectedError: ErrCleanerUnavailable,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			db, mock, err := sqlmock.New()
			if err != nil {
				t.Fatal(err)
			}
			defer db.Close()

			input := validRepeatScheduleTransaction()
			input.BufferMinutes = tt.buffer

			mock.ExpectBegin()

			lock := expectRepeatScheduleLock(mock)

			if tt.lockError != nil {
				lock.WillReturnError(tt.lockError)
			} else {
				lock.WillReturnResult(sqlmock.NewResult(0, 1))

				expectRepeatSecurity(mock, nil, nil, nil)

				query := expectRepeatScheduleConflict(
					mock,
					input.ScheduledAt,
					input.ScheduledEndAt,
					input.BufferMinutes,
				)

				if tt.queryError != nil {
					query.WillReturnError(tt.queryError)
				} else {
					query.WillReturnRows(
						sqlmock.NewRows([]string{"exists"}).
							AddRow(tt.conflict),
					)
				}
			}

			mock.ExpectRollback()

			repo := NewSQLRepository(db)

			request, err := repo.CreateBookAgainTransaction(
				context.Background(), input,
			)

			if request != nil {
				t.Fatalf("unexpected request: %+v", request)
			}

			if !errors.Is(err, tt.expectedError) {
				t.Fatalf("expected %v, got %v", tt.expectedError, err)
			}

			if err := mock.ExpectationsWereMet(); err != nil {
				t.Fatal(err)
			}
		})
	}
}
