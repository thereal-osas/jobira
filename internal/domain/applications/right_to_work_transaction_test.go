package applications

import (
	"context"
	"database/sql"
	"errors"
	"testing"

	"github.com/DATA-DOG/go-sqlmock"
)

func TestAtomicRightToWorkAcceptance(t *testing.T) {
	databaseErr := errors.New("verification database unavailable")
	usageErr := errors.New("usage boundary reached")

	cases := []struct {
		name            string
		required        bool
		verified        bool
		verificationErr error
		expected        error
		reachesUsage    bool
	}{
		{
			"ordinary_job_without_verification",
			false, false, nil, usageErr, true,
		},
		{
			"restricted_job_valid_verification",
			true, true, nil, usageErr, true,
		},
		{
			"restricted_job_no_verification",
			true, false, sql.ErrNoRows,
			ErrRightToWorkRequired, false,
		},
		{
			"restricted_job_no_current_approval",
			true, false, sql.ErrNoRows,
			ErrRightToWorkRequired, false,
		},
		{
			"restricted_job_database_failure",
			true, false, databaseErr,
			ErrVerificationUnavailable, false,
		},
		{
			"ordinary_job_verification_not_consulted",
			false, false, databaseErr, usageErr, true,
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			repo, mock := newRepositoryMock(t)

			mock.ExpectBegin()

			mock.ExpectQuery(
				`SELECT client_id, status, requires_right_to_work\s+FROM jobs\s+WHERE id = \$1\s+FOR UPDATE`,
			).WithArgs(10).WillReturnRows(
				sqlmock.NewRows([]string{
					"client_id", "status", "requires_right_to_work",
				}).AddRow(30, "open", tc.required),
			)

			mock.ExpectQuery(
				`SELECT role, COALESCE\(account_family, ''\), account_status FROM users WHERE id = \$1 FOR SHARE`,
			).WithArgs(20).WillReturnRows(
				sqlmock.NewRows([]string{
					"role", "account_family", "account_status",
				}).AddRow("cleaner", "solo", "active"),
			)

			if tc.required {
				query := mock.ExpectQuery(
					`SELECT id\s+FROM verification_requests\s+WHERE user_id = \$1\s+AND company_id IS NULL\s+AND verification_type = 'right_to_work'\s+AND status = 'approved'\s+AND \(expires_at IS NULL OR expires_at > CURRENT_TIMESTAMP\)\s+ORDER BY id DESC\s+LIMIT 1\s+FOR SHARE`,
				).WithArgs(20)

				if tc.verified {
					query.WillReturnRows(
						sqlmock.NewRows([]string{"id"}).AddRow(99),
					)
				} else {
					query.WillReturnError(tc.verificationErr)
				}
			}

			if tc.reachesUsage {
				mock.ExpectExec(`INSERT INTO user_usage`).
					WithArgs(20, sqlmock.AnyArg()).
					WillReturnError(usageErr)
			}

			mock.ExpectRollback()

			application := validAtomicApplication()

			err := repo.CreateWithApplicationUsage(
				context.Background(),
				application,
				allowAtomicApplication,
			)

			if !errors.Is(err, tc.expected) {
				t.Fatalf("expected %v, got %v", tc.expected, err)
			}

			assertAtomicApplicationUnchanged(t, application)
			assertAtomicTimelineExpectations(t, mock)
		})
	}
}
