package accountclosure

import (
	"context"
	"errors"
	"testing"

	"github.com/DATA-DOG/go-sqlmock"
)

func TestClosureTalentPoolTransaction(t *testing.T) {
	cases := []struct {
		name     string
		current  State
		update   bool
		withdraw bool
		failure  string
		expected State
	}{
		{
			name:     "active_closure_withdraws_pending",
			current:  StateActive,
			update:   true,
			withdraw: true,
			expected: StateClosing,
		},
		{
			name:     "repeated_request_reconciles_pending",
			current:  StateClosing,
			withdraw: true,
			expected: StateClosing,
		},
		{
			name:     "closed_account_is_idempotent",
			current:  StateClosed,
			expected: StateClosed,
		},
		{
			name:     "withdrawal_failure_rolls_back",
			current:  StateActive,
			update:   true,
			withdraw: true,
			failure:  "withdraw",
			expected: StateActive,
		},
		{
			name:     "state_update_failure_rolls_back",
			current:  StateActive,
			update:   true,
			failure:  "update",
			expected: StateActive,
		},
		{
			name:     "commit_failure_not_reported_as_success",
			current:  StateActive,
			update:   true,
			withdraw: true,
			failure:  "commit",
			expected: StateActive,
		},
		{
			name:     "suspended_account_requires_support",
			current:  State("suspended"),
			failure:  "state",
			expected: State("suspended"),
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			db, mock, err := sqlmock.New()
			if err != nil {
				t.Fatal(err)
			}
			defer db.Close()

			repo := NewSQLRepository(db)
			injected := errors.New("injected failure")

			mock.ExpectBegin()

			mock.ExpectQuery(
				`SELECT account_status FROM users WHERE id = \$1 AND .*role = 'cleaner'.*account_family IN.*role = 'company'.*role = 'recruiter'.*role = 'client'.*FOR UPDATE`,
			).
				WithArgs(10).
				WillReturnRows(
					sqlmock.NewRows(
						[]string{"account_status"},
					).AddRow(string(tc.current)),
				)

			if tc.update {
				expectation := mock.ExpectExec(
					`UPDATE users SET account_status = 'closing'`,
				).WithArgs(10)

				if tc.failure == "update" {
					expectation.WillReturnError(injected)
				} else {
					expectation.WillReturnResult(
						sqlmock.NewResult(0, 1),
					)
				}
			}

			if tc.withdraw {
				expectation := mock.ExpectExec(
					`UPDATE company_talent_pool AS tp SET status = 'withdrawn'.*WHERE tp.status = 'pending'.*tp.cleaner_id = \$1.*c.owner_id = \$1`,
				).WithArgs(10)

				if tc.failure == "withdraw" {
					expectation.WillReturnError(injected)
				} else {
					expectation.WillReturnResult(
						sqlmock.NewResult(0, 2),
					)
				}
			}

			switch tc.failure {
			case "update", "withdraw", "state":
				mock.ExpectRollback()
			case "commit":
				mock.ExpectCommit().WillReturnError(injected)
			default:
				mock.ExpectCommit()
			}

			state, err := repo.Request(
				context.Background(), 10,
			)

			if state != tc.expected {
				t.Fatalf(
					"state=%s expected=%s error=%v",
					state, tc.expected, err,
				)
			}

			if tc.failure == "" && err != nil {
				t.Fatal(err)
			}

			if tc.failure != "" && err == nil {
				t.Fatal("expected transaction failure")
			}

			if err := mock.ExpectationsWereMet(); err != nil {
				t.Fatal(err)
			}
		})
	}

	t.Run("missing_account_rejected", func(t *testing.T) {
		db, mock, err := sqlmock.New()
		if err != nil {
			t.Fatal(err)
		}
		defer db.Close()

		repo := NewSQLRepository(db)

		_, err = repo.Request(context.Background(), 0)

		if !errors.Is(err, ErrAccountNotFound) {
			t.Fatalf("unexpected error: %v", err)
		}

		if err := mock.ExpectationsWereMet(); err != nil {
			t.Fatal(err)
		}
	})
}
