package billing

import (
	"context"
	"database/sql"
	"errors"
	"testing"

	"github.com/DATA-DOG/go-sqlmock"
)

const familySecurityQuery = `(?s)SELECT.*current_plan.role_type.*current_plan.plan_type.*requested_plan.role_type.*requested_plan.plan_type.*FROM user_subscriptions.*FOR SHARE OF current_plan, requested_plan`

func newFamilySecurityTransaction(
	t *testing.T,
) (*sql.Tx, sqlmock.Sqlmock) {
	t.Helper()

	db, mock, err := sqlmock.New()
	if err != nil {
		t.Fatal(err)
	}

	t.Cleanup(func() {
		db.Close()
	})

	mock.ExpectBegin()

	tx, err := db.BeginTx(
		context.Background(),
		nil,
	)
	if err != nil {
		t.Fatal(err)
	}

	return tx, mock
}

func familySecurityRows() *sqlmock.Rows {
	return sqlmock.NewRows([]string{
		"current_role",
		"current_plan_type",
		"requested_role",
		"requested_plan_type",
	})
}

func finishFamilySecurityTransaction(
	t *testing.T,
	tx *sql.Tx,
	mock sqlmock.Sqlmock,
) {
	t.Helper()

	mock.ExpectRollback()

	if err := tx.Rollback(); err != nil {
		t.Fatal(err)
	}

	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatal(err)
	}
}

func TestTransactionalFamilySecurityValidPlans(t *testing.T) {
	for _, family := range supportedFamilySecurityFixtures() {
		t.Run(family.plan, func(t *testing.T) {
			tx, mock := newFamilySecurityTransaction(t)

			mock.ExpectQuery(familySecurityQuery).
				WithArgs(uint(19), "sub_123", uint(12)).
				WillReturnRows(
					familySecurityRows().AddRow(
						family.role,
						family.plan,
						family.role,
						family.plan,
					),
				)

			err := ensureSubscriptionFamilyChange(
				context.Background(),
				tx,
				19,
				"sub_123",
				12,
			)

			if err != nil {
				t.Fatalf("valid family rejected: %v", err)
			}

			finishFamilySecurityTransaction(t, tx, mock)
		})
	}
}

func TestTransactionalFamilySecurityRejectsEscalation(t *testing.T) {
	families := supportedFamilySecurityFixtures()

	for _, current := range families {
		for _, requested := range families {
			if current == requested {
				continue
			}

			t.Run(
				current.plan+"_to_"+requested.plan,
				func(t *testing.T) {
					tx, mock := newFamilySecurityTransaction(t)

					mock.ExpectQuery(familySecurityQuery).
						WithArgs(uint(19), "sub_123", uint(12)).
						WillReturnRows(
							familySecurityRows().AddRow(
								current.role,
								current.plan,
								requested.role,
								requested.plan,
							),
						)

					err := ensureSubscriptionFamilyChange(
						context.Background(),
						tx,
						19,
						"sub_123",
						12,
					)

					if !errors.Is(
						err,
						ErrIncompatibleSubscriptionFamily,
					) {
						t.Fatalf(
							"expected incompatible family, got %v",
							err,
						)
					}

					if errors.Is(err, ErrSubscriptionNotFound) {
						t.Fatal("unsafe checkout fallback classification")
					}

					finishFamilySecurityTransaction(t, tx, mock)
				},
			)
		}
	}
}

func TestTransactionalFamilySecurityMissingRecords(t *testing.T) {
	cases := []struct {
		name     string
		exists   bool
		expected error
	}{
		{
			"missing_subscription",
			false,
			ErrSubscriptionNotFound,
		},
		{
			"existing_subscription_invalid_plan",
			true,
			ErrIncompatibleSubscriptionFamily,
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			tx, mock := newFamilySecurityTransaction(t)

			mock.ExpectQuery(familySecurityQuery).
				WithArgs(uint(19), "sub_123", uint(12)).
				WillReturnRows(familySecurityRows())

			mock.ExpectQuery(
				`(?s)SELECT EXISTS.*FROM user_subscriptions`,
			).
				WithArgs(uint(19), "sub_123").
				WillReturnRows(
					sqlmock.NewRows([]string{"exists"}).
						AddRow(tc.exists),
				)

			err := ensureSubscriptionFamilyChange(
				context.Background(),
				tx,
				19,
				"sub_123",
				12,
			)

			if !errors.Is(err, tc.expected) {
				t.Fatalf(
					"expected %v, got %v",
					tc.expected,
					err,
				)
			}

			finishFamilySecurityTransaction(t, tx, mock)
		})
	}
}

func TestTransactionalFamilySecurityDatabaseFailures(t *testing.T) {
	expectedErr := errors.New("database unavailable")

	t.Run("family_lookup_failure", func(t *testing.T) {
		tx, mock := newFamilySecurityTransaction(t)

		mock.ExpectQuery(familySecurityQuery).
			WithArgs(uint(19), "sub_123", uint(12)).
			WillReturnError(expectedErr)

		err := ensureSubscriptionFamilyChange(
			context.Background(),
			tx,
			19,
			"sub_123",
			12,
		)

		if !errors.Is(err, expectedErr) {
			t.Fatalf("expected database error, got %v", err)
		}

		finishFamilySecurityTransaction(t, tx, mock)
	})

	t.Run("existence_lookup_failure", func(t *testing.T) {
		tx, mock := newFamilySecurityTransaction(t)

		mock.ExpectQuery(familySecurityQuery).
			WithArgs(uint(19), "sub_123", uint(12)).
			WillReturnRows(familySecurityRows())

		mock.ExpectQuery(
			`(?s)SELECT EXISTS.*FROM user_subscriptions`,
		).
			WithArgs(uint(19), "sub_123").
			WillReturnError(expectedErr)

		err := ensureSubscriptionFamilyChange(
			context.Background(),
			tx,
			19,
			"sub_123",
			12,
		)

		if !errors.Is(err, expectedErr) {
			t.Fatalf("expected database error, got %v", err)
		}

		finishFamilySecurityTransaction(t, tx, mock)
	})

	t.Run("invalid_transaction", func(t *testing.T) {
		err := ensureSubscriptionFamilyChange(
			context.Background(),
			nil,
			19,
			"sub_123",
			12,
		)

		if !errors.Is(err, ErrInvalidInput) {
			t.Fatalf("expected invalid input, got %v", err)
		}
	})
}
