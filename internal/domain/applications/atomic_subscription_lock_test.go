package applications

import (
	"context"
	"errors"
	"testing"

	"github.com/DATA-DOG/go-sqlmock"
)

func TestAtomicSubscriptionLockSecurity_FreeAccess(t *testing.T) {
	cases := []struct {
		name string
		rows *sqlmock.Rows
	}{
		{
			"no_subscription",
			sqlmock.NewRows([]string{"plan_id"}),
		},
		{
			"null_plan",
			sqlmock.NewRows([]string{"plan_id"}).AddRow(nil),
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			repo, mock := newRepositoryMock(t)

			mock.ExpectBegin()

			mock.ExpectQuery(
				`SELECT plan_id FROM user_subscriptions WHERE user_id = \$1 FOR SHARE`,
			).
				WithArgs(20).
				WillReturnRows(tc.rows)

			mock.ExpectRollback()

			tx, err := repo.db.Begin()
			if err != nil {
				t.Fatal(err)
			}
			defer tx.Rollback()

			if err := lockApplicationSubscription(
				context.Background(), tx, 20,
			); err != nil {
				t.Fatal(err)
			}

			if err := tx.Rollback(); err != nil {
				t.Fatal(err)
			}

			assertAtomicTimelineExpectations(t, mock)
		})
	}
}

func TestAtomicSubscriptionLockSecurity_PaidAccess(t *testing.T) {
	cases := []struct {
		name   string
		planID int
	}{
		{"solo_plan", 11},
		{"company_plan", 3},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			repo, mock := newRepositoryMock(t)

			mock.ExpectBegin()

			mock.ExpectQuery(
				`SELECT plan_id FROM user_subscriptions WHERE user_id = \$1 FOR SHARE`,
			).
				WithArgs(20).
				WillReturnRows(
					sqlmock.NewRows([]string{"plan_id"}).
						AddRow(tc.planID),
				)

			mock.ExpectQuery(
				`SELECT id FROM subscription_plans WHERE id = \$1 FOR SHARE`,
			).
				WithArgs(tc.planID).
				WillReturnRows(
					sqlmock.NewRows([]string{"id"}).
						AddRow(tc.planID),
				)

			mock.ExpectRollback()

			tx, err := repo.db.Begin()
			if err != nil {
				t.Fatal(err)
			}
			defer tx.Rollback()

			if err := lockApplicationSubscription(
				context.Background(), tx, 20,
			); err != nil {
				t.Fatal(err)
			}

			if err := tx.Rollback(); err != nil {
				t.Fatal(err)
			}

			assertAtomicTimelineExpectations(t, mock)
		})
	}
}

func TestAtomicSubscriptionLockSecurity_DatabaseFailure(t *testing.T) {
	cases := []struct {
		name        string
		planFailure bool
	}{
		{"subscription_lock_failure", false},
		{"plan_lock_failure", true},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			repo, mock := newRepositoryMock(t)

			expectedErr := errors.New("database lock failure")

			mock.ExpectBegin()

			query := mock.ExpectQuery(
				`SELECT plan_id FROM user_subscriptions`,
			).WithArgs(20)

			if tc.planFailure {
				query.WillReturnRows(
					sqlmock.NewRows([]string{"plan_id"}).
						AddRow(11),
				)

				mock.ExpectQuery(
					`SELECT id FROM subscription_plans`,
				).
					WithArgs(11).
					WillReturnError(expectedErr)
			} else {
				query.WillReturnError(expectedErr)
			}

			mock.ExpectRollback()

			tx, err := repo.db.Begin()
			if err != nil {
				t.Fatal(err)
			}
			defer tx.Rollback()

			err = lockApplicationSubscription(
				context.Background(), tx, 20,
			)

			if !errors.Is(err, expectedErr) {
				t.Fatalf("expected lock failure, got %v", err)
			}

			if err := tx.Rollback(); err != nil {
				t.Fatal(err)
			}

			assertAtomicTimelineExpectations(t, mock)
		})
	}
}

func TestAtomicSubscriptionLockSecurity_MissingPlan(t *testing.T) {
	cases := []struct {
		name   string
		planID int
	}{
		{"missing_plan_11", 11},
		{"missing_plan_999", 999},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			repo, mock := newRepositoryMock(t)

			mock.ExpectBegin()

			mock.ExpectQuery(
				`SELECT plan_id FROM user_subscriptions`,
			).
				WithArgs(20).
				WillReturnRows(
					sqlmock.NewRows([]string{"plan_id"}).
						AddRow(tc.planID),
				)

			mock.ExpectQuery(
				`SELECT id FROM subscription_plans`,
			).
				WithArgs(tc.planID).
				WillReturnRows(
					sqlmock.NewRows([]string{"id"}),
				)

			mock.ExpectRollback()

			tx, err := repo.db.Begin()
			if err != nil {
				t.Fatal(err)
			}
			defer tx.Rollback()

			// A missing plan does not grant paid access.
			// The existing entitlement checker determines access.
			if err := lockApplicationSubscription(
				context.Background(), tx, 20,
			); err != nil {
				t.Fatal(err)
			}

			if err := tx.Rollback(); err != nil {
				t.Fatal(err)
			}

			assertAtomicTimelineExpectations(t, mock)
		})
	}
}
