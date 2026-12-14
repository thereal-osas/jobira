package bookingsecurity

import (
	"context"
	"database/sql"
	"errors"
	"testing"

	"github.com/DATA-DOG/go-sqlmock"
)

func TestLockBookingUsers(t *testing.T) {
	databaseErr := errors.New("user lock database failure")

	tests := []struct {
		name     string
		client   uint
		cleaner  uint
		lockIDs  []uint
		failAt   uint
		wrongID  bool
		queryErr error
		wantErr  error
	}{
		{
			name:    "ascending_user_ids",
			client:  5,
			cleaner: 30,
			lockIDs: []uint{5, 30},
		},
		{
			name:    "descending_user_ids",
			client:  30,
			cleaner: 5,
			lockIDs: []uint{5, 30},
		},
		{
			name:    "same_user_locked_once",
			client:  5,
			cleaner: 5,
			lockIDs: []uint{5},
		},
		{
			name:    "invalid_client",
			cleaner: 30,
			wantErr: ErrForbidden,
		},
		{
			name:    "invalid_cleaner",
			client:  5,
			wantErr: ErrForbidden,
		},
		{
			name:     "first_user_deleted",
			client:   5,
			cleaner:  30,
			lockIDs:  []uint{5},
			failAt:   5,
			queryErr: sql.ErrNoRows,
			wantErr:  ErrForbidden,
		},
		{
			name:     "second_user_deleted",
			client:   5,
			cleaner:  30,
			lockIDs:  []uint{5, 30},
			failAt:   30,
			queryErr: sql.ErrNoRows,
			wantErr:  ErrForbidden,
		},
		{
			name:     "first_lock_database_failure",
			client:   5,
			cleaner:  30,
			lockIDs:  []uint{5},
			failAt:   5,
			queryErr: databaseErr,
			wantErr:  databaseErr,
		},
		{
			name:     "second_lock_database_failure",
			client:   5,
			cleaner:  30,
			lockIDs:  []uint{5, 30},
			failAt:   30,
			queryErr: databaseErr,
			wantErr:  databaseErr,
		},
		{
			name:    "unexpected_user_identity",
			client:  5,
			cleaner: 30,
			lockIDs: []uint{5},
			failAt:  5,
			wrongID: true,
			wantErr: ErrForbidden,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			db, mock, err := sqlmock.New()
			if err != nil {
				t.Fatal(err)
			}
			defer db.Close()

			ctx := context.Background()

			mock.ExpectBegin()

			for _, id := range tt.lockIDs {
				query := mock.ExpectQuery(
					`SELECT id\s+FROM users\s+WHERE id = \$1\s+AND account_status = 'active'\s+FOR SHARE`,
				).WithArgs(id)

				if id == tt.failAt && tt.queryErr != nil {
					query.WillReturnError(tt.queryErr)
					continue
				}

				returnedID := id

				if id == tt.failAt && tt.wrongID {
					returnedID = 99
				}

				query.WillReturnRows(
					sqlmock.NewRows(
						[]string{"id"},
					).AddRow(returnedID),
				)
			}

			mock.ExpectRollback()

			tx, err := db.BeginTx(ctx, nil)
			if err != nil {
				t.Fatal(err)
			}
			defer tx.Rollback()

			err = LockBookingUsers(
				ctx,
				tx,
				tt.client,
				tt.cleaner,
			)

			if !errors.Is(err, tt.wantErr) {
				t.Fatalf(
					"expected %v, got %v",
					tt.wantErr,
					err,
				)
			}

			if err := tx.Rollback(); err != nil {
				t.Fatal(err)
			}

			if err := mock.ExpectationsWereMet(); err != nil {
				t.Fatal(err)
			}
		})
	}

	t.Run("missing_transaction", func(t *testing.T) {
		err := LockBookingUsers(
			context.Background(),
			nil,
			5,
			30,
		)

		if !errors.Is(err, ErrForbidden) {
			t.Fatalf("expected forbidden, got %v", err)
		}
	})
}
