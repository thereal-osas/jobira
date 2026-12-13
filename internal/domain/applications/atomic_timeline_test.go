package applications

import (
	"context"
	"database/sql"
	"errors"
	"testing"

	"github.com/DATA-DOG/go-sqlmock"
)

func prepareAtomicTimelineTransaction(
	mock sqlmock.Sqlmock,
) {
	mock.ExpectBegin()

	mock.ExpectQuery(`SELECT client_id, status, requires_right_to_work FROM jobs`).
		WithArgs(10).
		WillReturnRows(
			sqlmock.NewRows([]string{"client_id", "status", "requires_right_to_work"}).
				AddRow(30, "open", false),
		)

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

	expectAtomicLifetimeAllowance(mock)
	mock.ExpectQuery(`SELECT talent_pool_entry_id, client_id`).
		WithArgs(10, 20).
		WillReturnRows(
			sqlmock.NewRows([]string{
				"talent_pool_entry_id",
				"client_id",
			}),
		)

	mock.ExpectQuery(`INSERT INTO applications`).
		WithArgs(
			10,
			20,
			"Available for this job",
			1500,
			"pending",
			sqlmock.AnyArg(),
			sqlmock.AnyArg(),
			nil,
		).
		WillReturnRows(
			sqlmock.NewRows([]string{"id"}).
				AddRow(100),
		)

	mock.ExpectExec(`UPDATE user_usage`).
		WithArgs(20, sqlmock.AnyArg(), 1).
		WillReturnResult(sqlmock.NewResult(0, 1))

	mock.ExpectExec(`UPDATE user_daily_access`).
		WithArgs(20, sqlmock.AnyArg()).
		WillReturnResult(sqlmock.NewResult(0, 1))
}

func expectAtomicTimeline(
	mock sqlmock.Sqlmock,
) *sqlmock.ExpectedExec {
	return mock.ExpectExec(`INSERT INTO application_timeline`).
		WithArgs(
			100,
			"pending",
			20,
			"Application submitted",
			sqlmock.AnyArg(),
		)
}

func assertAtomicTimelineExpectations(
	t *testing.T,
	mock sqlmock.Sqlmock,
) {
	t.Helper()

	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatalf("unmet SQL expectations: %v", err)
	}
}

func assertAtomicApplicationUnchanged(
	t *testing.T,
	application *Application,
) {
	t.Helper()

	if application.ID != 0 ||
		application.Status != "" ||
		!application.CreatedAt.IsZero() ||
		!application.UpdatedAt.IsZero() {
		t.Fatalf("failed transaction modified application: %+v", application)
	}
}

func TestAtomicTimelineSecurity_Success(t *testing.T) {
	repo, mock := newRepositoryMock(t)

	prepareAtomicTimelineTransaction(mock)

	expectAtomicTimeline(mock).
		WillReturnResult(sqlmock.NewResult(0, 1))

	mock.ExpectCommit()

	application := validAtomicApplication()

	accessCalls := 0

	err := repo.CreateWithApplicationUsage(
		context.Background(),
		application,
		func(ctx context.Context, tx *sql.Tx, userID uint) error {
			accessCalls++

			if tx == nil || userID != 20 {
				t.Fatal("incorrect transactional access context")
			}

			return nil
		},
	)

	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	if accessCalls != 1 {
		t.Fatalf("expected one access check, got %d", accessCalls)
	}

	if application.ID != 100 ||
		application.Status != "pending" ||
		application.CreatedAt.IsZero() ||
		!application.CreatedAt.Equal(application.UpdatedAt) {
		t.Fatalf("incorrect committed application: %+v", application)
	}

	assertAtomicTimelineExpectations(t, mock)
}

func TestAtomicTimelineSecurity_InsertFailure(t *testing.T) {
	cases := []struct {
		name string
		err  error
	}{
		{"database_failure", errors.New("timeline database failure")},
		{"foreign_key_failure", errors.New("timeline foreign key violation")},
		{"constraint_failure", errors.New("timeline check violation")},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			repo, mock := newRepositoryMock(t)

			prepareAtomicTimelineTransaction(mock)

			expectAtomicTimeline(mock).
				WillReturnError(tc.err)

			mock.ExpectRollback()

			application := validAtomicApplication()

			err := repo.CreateWithApplicationUsage(
				context.Background(),
				application,
				allowAtomicApplication,
			)

			if !errors.Is(err, tc.err) {
				t.Fatalf("expected timeline failure, got %v", err)
			}

			assertAtomicApplicationUnchanged(t, application)
			assertAtomicTimelineExpectations(t, mock)
		})
	}
}

func TestAtomicTimelineSecurity_RowIntegrity(t *testing.T) {
	cases := []struct {
		name   string
		result sql.Result
	}{
		{
			"zero_rows",
			sqlmock.NewResult(0, 0),
		},
		{
			"multiple_rows",
			sqlmock.NewResult(0, 2),
		},
		{
			"row_count_failure",
			sqlmock.NewErrorResult(errors.New("row count unavailable")),
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			repo, mock := newRepositoryMock(t)

			prepareAtomicTimelineTransaction(mock)

			expectAtomicTimeline(mock).
				WillReturnResult(tc.result)

			mock.ExpectRollback()

			application := validAtomicApplication()

			err := repo.CreateWithApplicationUsage(
				context.Background(),
				application,
				allowAtomicApplication,
			)

			if err == nil {
				t.Fatal("invalid timeline result accepted")
			}

			assertAtomicApplicationUnchanged(t, application)
			assertAtomicTimelineExpectations(t, mock)
		})
	}
}

func TestAtomicTimelineSecurity_CommitFailure(t *testing.T) {
	cases := []struct {
		name string
		err  error
	}{
		{"commit_database_failure", errors.New("commit failed")},
		{"commit_serialization_failure", errors.New("serialization failure")},
		{"commit_connection_failure", errors.New("connection lost")},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			repo, mock := newRepositoryMock(t)

			prepareAtomicTimelineTransaction(mock)

			expectAtomicTimeline(mock).
				WillReturnResult(sqlmock.NewResult(0, 1))

			mock.ExpectCommit().
				WillReturnError(tc.err)

			application := validAtomicApplication()

			err := repo.CreateWithApplicationUsage(
				context.Background(),
				application,
				allowAtomicApplication,
			)

			if !errors.Is(err, tc.err) {
				t.Fatalf("expected commit failure, got %v", err)
			}

			assertAtomicApplicationUnchanged(t, application)
			assertAtomicTimelineExpectations(t, mock)
		})
	}
}
