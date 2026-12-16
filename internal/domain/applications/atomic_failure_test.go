package applications

import (
	"context"
	"database/sql"
	"errors"
	"testing"

	"github.com/DATA-DOG/go-sqlmock"
)

func expectAtomicFailureJob(
	mock sqlmock.Sqlmock,
) {
	mock.ExpectBegin()

	mock.ExpectQuery(`SELECT client_id, status, requires_right_to_work FROM jobs`).
		WithArgs(10).
		WillReturnRows(
			sqlmock.NewRows([]string{"client_id", "status", "requires_right_to_work"}).
				AddRow(30, "open", false),
		)
}

func expectAtomicFailureUsage(
	mock sqlmock.Sqlmock,
) {
	mock.ExpectQuery(`SELECT role, COALESCE\(account_family, ''\), account_status FROM users WHERE id = \$1 FOR SHARE`).
		WithArgs(20).
		WillReturnRows(
			sqlmock.NewRows([]string{"role", "account_family", "account_status"}).AddRow("cleaner", "solo", "active"),
		)

	mock.ExpectExec(`INSERT INTO user_usage`).
		WithArgs(20, sqlmock.AnyArg()).
		WillReturnResult(sqlmock.NewResult(0, 1))

	mock.ExpectQuery(`SELECT user_id FROM user_usage`).
		WithArgs(20).
		WillReturnRows(
			sqlmock.NewRows([]string{"user_id"}).
				AddRow(20),
		)

	mock.ExpectExec(`INSERT INTO user_daily_access`).
		WithArgs(20, sqlmock.AnyArg()).
		WillReturnResult(sqlmock.NewResult(0, 1))

	mock.ExpectQuery(`SELECT user_id FROM user_daily_access`).
		WithArgs(20).
		WillReturnRows(
			sqlmock.NewRows([]string{"user_id"}).
				AddRow(20),
		)

	mock.ExpectQuery(`SELECT plan_id FROM user_subscriptions`).
		WithArgs(20).
		WillReturnRows(
			sqlmock.NewRows([]string{"plan_id"}),
		)
}

func expectAtomicFailureInsert(
	mock sqlmock.Sqlmock,
) *sqlmock.ExpectedQuery {
	mock.ExpectQuery(`SELECT talent_pool_entry_id, client_id`).
		WithArgs(10, 20).
		WillReturnRows(
			sqlmock.NewRows([]string{
				"talent_pool_entry_id",
				"client_id",
			}),
		)

	return mock.ExpectQuery(`INSERT INTO applications`).
		WithArgs(
			10,
			20,
			"Available for this job",
			1500,
			"pending",
			sqlmock.AnyArg(),
			sqlmock.AnyArg(),
			nil,
		)
}

func TestAtomicFailureSecurity_JobRejection(t *testing.T) {
	cases := []struct {
		name     string
		owner    int
		status   string
		expected error
	}{
		{
			"own_job",
			20,
			"open",
			ErrCannotApplyToOwnJob,
		},
		{
			"closed_job",
			30,
			"closed",
			ErrJobNotOpen,
		},
		{
			"paused_job",
			30,
			"paused",
			ErrJobNotOpen,
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			repo, mock := newRepositoryMock(t)

			mock.ExpectBegin()

			mock.ExpectQuery(`SELECT client_id, status, requires_right_to_work FROM jobs`).
				WithArgs(10).
				WillReturnRows(
					sqlmock.NewRows([]string{"client_id", "status", "requires_right_to_work"}).
						AddRow(tc.owner, tc.status, false),
				)

			mock.ExpectRollback()

			application := validAtomicApplication()
			accessCalled := false

			err := repo.CreateWithApplicationUsage(
				context.Background(),
				application,
				func(ctx context.Context, tx *sql.Tx, userID uint) error {
					accessCalled = true
					return nil
				},
			)

			if !errors.Is(err, tc.expected) {
				t.Fatalf("expected %v, got %v", tc.expected, err)
			}

			if accessCalled {
				t.Fatal("access checker called for rejected job")
			}

			assertAtomicApplicationUnchanged(t, application)
			assertAtomicTimelineExpectations(t, mock)
		})
	}
}

func TestAtomicFailureSecurity_AccessRejection(t *testing.T) {
	cases := []struct {
		name string
		err  error
	}{
		{
			"allowance_exhausted",
			errors.New("application allowance exhausted"),
		},
		{
			"entitlement_database_failure",
			errors.New("entitlement database unavailable"),
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			repo, mock := newRepositoryMock(t)

			expectAtomicFailureJob(mock)
			expectAtomicFailureUsage(mock)

			mock.ExpectRollback()

			application := validAtomicApplication()

			calls := 0

			err := repo.CreateWithApplicationUsage(
				context.Background(),
				application,
				func(ctx context.Context, tx *sql.Tx, userID uint) error {
					calls++

					if tx == nil || userID != 20 {
						t.Fatal("incorrect transaction access context")
					}

					return tc.err
				},
			)

			if !errors.Is(err, tc.err) {
				t.Fatalf("expected access rejection, got %v", err)
			}

			if calls != 1 {
				t.Fatalf("expected one access check, got %d", calls)
			}

			assertAtomicApplicationUnchanged(t, application)
			assertAtomicTimelineExpectations(t, mock)
		})
	}
}

func TestAtomicFailureSecurity_InsertRejection(t *testing.T) {
	databaseErr := errors.New("application insert failed")

	cases := []struct {
		name      string
		insertErr error
		expected  error
	}{
		{
			"duplicate_application",
			errors.New("duplicate key value violates unique constraint"),
			ErrAlreadyApplied,
		},
		{
			"application_database_failure",
			databaseErr,
			databaseErr,
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			repo, mock := newRepositoryMock(t)

			expectAtomicFailureJob(mock)
			expectAtomicFailureUsage(mock)

			expectAtomicLifetimeAllowance(mock)
			expectAtomicFailureInsert(mock).
				WillReturnError(tc.insertErr)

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

func TestAtomicFailureSecurity_CounterRejection(t *testing.T) {
	cases := []struct {
		name     string
		daily    bool
		zeroRows bool
	}{
		{"lifetime_update_failure", false, false},
		{"lifetime_missing_row", false, true},
		{"daily_update_failure", true, false},
		{"daily_missing_row", true, true},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			repo, mock := newRepositoryMock(t)

			expectAtomicFailureJob(mock)
			expectAtomicFailureUsage(mock)

			expectAtomicLifetimeAllowance(mock)
			expectAtomicFailureInsert(mock).
				WillReturnRows(
					sqlmock.NewRows([]string{"id"}).
						AddRow(100),
				)

			lifetime := mock.ExpectExec(`UPDATE user_usage`).
				WithArgs(20, sqlmock.AnyArg(), 1)

			failure := lifetime

			if tc.daily {
				lifetime.WillReturnResult(
					sqlmock.NewResult(0, 1),
				)

				failure = mock.ExpectExec(`UPDATE user_daily_access`).
					WithArgs(20, sqlmock.AnyArg())
			}

			expectedErr := errors.New("counter update failed")

			if tc.zeroRows {
				failure.WillReturnResult(
					sqlmock.NewResult(0, 0),
				)
			} else {
				failure.WillReturnError(expectedErr)
			}

			mock.ExpectRollback()

			application := validAtomicApplication()

			err := repo.CreateWithApplicationUsage(
				context.Background(),
				application,
				allowAtomicApplication,
			)

			if err == nil {
				t.Fatal("counter failure was accepted")
			}

			if !tc.zeroRows && !errors.Is(err, expectedErr) {
				t.Fatalf("expected counter failure, got %v", err)
			}

			assertAtomicApplicationUnchanged(t, application)
			assertAtomicTimelineExpectations(t, mock)
		})
	}
}
