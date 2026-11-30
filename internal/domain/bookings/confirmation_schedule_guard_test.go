package bookings

import (
	"context"
	"database/sql"
	"errors"
	"testing"
	"time"

	"github.com/DATA-DOG/go-sqlmock"
)

func TestConfirmationScheduleGuard(t *testing.T) {
	start := time.Date(2027, 3, 10, 10, 0, 0, 0, time.UTC)
	end := start.Add(2 * time.Hour)

	tests := []struct {
		name          string
		start         sql.NullTime
		end           sql.NullTime
		bufferMinutes int
		conflict      bool
		wantErr       error
	}{
		{
			name:          "default 30 minute buffer",
			start:         sql.NullTime{Time: start, Valid: true},
			end:           sql.NullTime{Time: end, Valid: true},
			bufferMinutes: 30,
		},
		{
			name:          "confirmed booking conflict",
			start:         sql.NullTime{Time: start, Valid: true},
			end:           sql.NullTime{Time: end, Valid: true},
			bufferMinutes: 30,
			conflict:      true,
			wantErr:       ErrBookingConflict,
		},
		{
			name:          "custom 45 minute buffer",
			start:         sql.NullTime{Time: start, Valid: true},
			end:           sql.NullTime{Time: end, Valid: true},
			bufferMinutes: 45,
		},
		{
			name:          "zero minute buffer",
			start:         sql.NullTime{Time: start, Valid: true},
			end:           sql.NullTime{Time: end, Valid: true},
			bufferMinutes: 0,
		},
		{
			name: "legacy booking without schedule",
		},
		{
			name:    "partially specified schedule",
			start:   sql.NullTime{Time: start, Valid: true},
			wantErr: ErrInvalidInput,
		},
		{
			name:    "invalid schedule range",
			start:   sql.NullTime{Time: end, Valid: true},
			end:     sql.NullTime{Time: start, Valid: true},
			wantErr: ErrInvalidInput,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			db, mock, err := sqlmock.New()
			if err != nil {
				t.Fatal(err)
			}
			defer db.Close()

			mock.ExpectBegin()

			tx, err := db.Begin()
			if err != nil {
				t.Fatal(err)
			}

			validSchedule := tt.start.Valid &&
				tt.end.Valid &&
				tt.end.Time.After(tt.start.Time)

			if validSchedule {
				mock.ExpectQuery("SELECT id FROM users").
					WithArgs(uint(20)).
					WillReturnRows(
						sqlmock.NewRows([]string{"id"}).AddRow(20),
					)

				mock.ExpectQuery("SELECT COALESCE").
					WithArgs(uint(20)).
					WillReturnRows(
						sqlmock.NewRows([]string{"coalesce"}).
							AddRow(tt.bufferMinutes),
					)

				buffer := time.Duration(tt.bufferMinutes) * time.Minute

				mock.ExpectQuery("SELECT EXISTS").
					WithArgs(
						uint(20),
						uint(10),
						tt.start.Time.Add(-buffer),
						tt.end.Time.Add(buffer),
					).
					WillReturnRows(
						sqlmock.NewRows([]string{"exists"}).
							AddRow(tt.conflict),
					)
			}

			err = checkConfirmationSchedule(
				context.Background(),
				tx,
				10,
				20,
				tt.start,
				tt.end,
			)

			if !errors.Is(err, tt.wantErr) {
				t.Fatalf("expected %v, got %v", tt.wantErr, err)
			}

			mock.ExpectRollback()

			if err := tx.Rollback(); err != nil {
				t.Fatal(err)
			}

			if err := mock.ExpectationsWereMet(); err != nil {
				t.Fatal(err)
			}
		})
	}
}
