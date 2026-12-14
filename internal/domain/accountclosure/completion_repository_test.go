package accountclosure

import (
	"context"
	"database/sql/driver"
	"errors"
	"fmt"
	"testing"

	"github.com/DATA-DOG/go-sqlmock"
)

func TestCompleteProtectedClosure(t *testing.T) {
	cases := []struct {
		name        string
		current     State
		index       int
		count       int64
		expected    State
		expectedErr error
	}{
		{"active_rejected", StateActive, -1, 0,
			StateActive, ErrInvalidState},
		{"closed_idempotent", StateClosed, -1, 0,
			StateClosed, nil},
		{"negative_count", StateClosing, 0, -1,
			StateClosing, ErrInvalidObligations},
		{"all_resolved", StateClosing, -1, 0,
			StateClosed, nil},
	}

	for i := 0; i < 8; i++ {
		cases = append(cases, struct {
			name        string
			current     State
			index       int
			count       int64
			expected    State
			expectedErr error
		}{
			fmt.Sprintf("obligation_%d", i+1),
			StateClosing, i, 1,
			StateClosing, ErrOutstandingObligations,
		})
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			db, mock, err := sqlmock.New(
				sqlmock.QueryMatcherOption(
					sqlmock.QueryMatcherEqual,
				),
			)
			if err != nil {
				t.Fatal(err)
			}
			defer db.Close()

			mock.ExpectBegin()

			mock.ExpectQuery(`
                SELECT account_status
                FROM users
                WHERE id = $1
                FOR UPDATE
            `).WithArgs(uint(10)).
				WillReturnRows(
					sqlmock.NewRows(
						[]string{"account_status"},
					).AddRow(string(tc.current)),
				)

			if tc.current == StateClosing {
				values := make([]driver.Value, 8)
				for i := range values {
					values[i] = int64(0)
				}
				if tc.index >= 0 {
					values[tc.index] = tc.count
				}

				mock.ExpectQuery(
					financialObligationsQuery,
				).WithArgs(uint(10)).
					WillReturnRows(
						sqlmock.NewRows([]string{
							"c1", "c2", "c3", "c4",
							"c5", "c6", "c7", "c8",
						}).AddRow(values...),
					)

				if tc.expected == StateClosed {
					mock.ExpectExec(`
                        UPDATE users
                        SET account_status = 'closed',
                            closure_completed_at = NOW(),
                            updated_at = NOW()
                        WHERE id = $1
                          AND account_status = 'closing'
                    `).WithArgs(uint(10)).
						WillReturnResult(
							sqlmock.NewResult(0, 1),
						)
				}
			}

			if tc.expectedErr != nil {
				mock.ExpectRollback()
			} else {
				mock.ExpectCommit()
			}

			repo := NewSQLRepository(db)

			state, err := repo.CompleteProtectedClosure(
				context.Background(), 10,
			)

			if !errors.Is(err, tc.expectedErr) {
				t.Fatalf("unexpected error: %v", err)
			}

			if state != tc.expected {
				t.Fatalf("unexpected state: %s", state)
			}

			if err := mock.ExpectationsWereMet(); err != nil {
				t.Fatal(err)
			}
		})
	}
}
