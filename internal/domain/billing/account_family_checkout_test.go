package billing

import (
	"context"
	"database/sql"
	"errors"
	"testing"

	"github.com/DATA-DOG/go-sqlmock"
)

func TestCheckoutAccountFamilyMatrix(t *testing.T) {
	families := []struct {
		family string
		role   string
		valid  bool
	}{
		{"solo", "cleaner", true},
		{"duo", "cleaner", true},
		{"small_team", "cleaner", true},
		{"company", "company", true},
		{"recruiter", "recruiter", true},
		{"household", "client", true},
		{"business_client", "client", true},
		{"", "user", false},
		{"admin", "admin", false},
	}

	for _, account := range families {
		for _, plan := range families {
			t.Run(account.family+"_to_"+plan.family, func(t *testing.T) {
				db, mock, err := sqlmock.New()
				if err != nil {
					t.Fatal(err)
				}
				defer db.Close()

				mock.ExpectQuery(
					`(?s)SELECT.*u\.role.*u\.account_family.*sp\.role_type.*sp\.plan_type.*FROM users.*sp\.is_active = true.*u\.account_status = 'active'`,
				).WithArgs(uint(42), uint(100)).
					WillReturnRows(
						sqlmock.NewRows([]string{
							"role", "family", "plan_role", "plan_family",
						}).AddRow(
							account.role,
							account.family,
							plan.role,
							plan.family,
						),
					)

				err = authorizeCheckoutAccount(
					context.Background(),
					NewSQLRepository(db),
					42,
					100,
				)

				allowed := account.valid &&
					plan.valid &&
					account.family == plan.family

				if allowed && err != nil {
					t.Fatal(err)
				}

				if !allowed &&
					!errors.Is(err, ErrIncompatibleSubscriptionFamily) {
					t.Fatalf("unexpected result: %v", err)
				}

				if err := mock.ExpectationsWereMet(); err != nil {
					t.Fatal(err)
				}
			})
		}
	}
}

func TestCheckoutAccountFamilyRoleMismatch(t *testing.T) {
	cases := []struct {
		role       string
		family     string
		planRole   string
		planFamily string
	}{
		{"admin", "household", "client", "household"},
		{"cleaner", "household", "client", "household"},
		{"client", "company", "company", "company"},
		{"user", "solo", "cleaner", "solo"},
		{"client", "business_client", "recruiter", "business_client"},
		{"company", "company", "client", "company"},
	}

	for _, tc := range cases {
		t.Run(tc.role+"_"+tc.family, func(t *testing.T) {
			db, mock, err := sqlmock.New()
			if err != nil {
				t.Fatal(err)
			}
			defer db.Close()

			mock.ExpectQuery("SELECT").
				WithArgs(uint(42), uint(100)).
				WillReturnRows(
					sqlmock.NewRows([]string{
						"role", "family", "plan_role", "plan_family",
					}).AddRow(
						tc.role,
						tc.family,
						tc.planRole,
						tc.planFamily,
					),
				)

			err = authorizeCheckoutAccount(
				context.Background(),
				NewSQLRepository(db),
				42,
				100,
			)

			if !errors.Is(err, ErrIncompatibleSubscriptionFamily) {
				t.Fatalf("unexpected result: %v", err)
			}

			if err := mock.ExpectationsWereMet(); err != nil {
				t.Fatal(err)
			}
		})
	}
}

func TestCheckoutAccountFamilyUnavailable(t *testing.T) {
	cases := []struct {
		name     string
		dbError  error
		expected error
	}{
		{"missing_user", sql.ErrNoRows, ErrIncompatibleSubscriptionFamily},
		{"inactive_account", sql.ErrNoRows, ErrIncompatibleSubscriptionFamily},
		{"inactive_plan", sql.ErrNoRows, ErrIncompatibleSubscriptionFamily},
		{"database_failure", sql.ErrConnDone, sql.ErrConnDone},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			db, mock, err := sqlmock.New()
			if err != nil {
				t.Fatal(err)
			}
			defer db.Close()

			mock.ExpectQuery("SELECT").
				WithArgs(uint(42), uint(100)).
				WillReturnError(tc.dbError)

			err = authorizeCheckoutAccount(
				context.Background(),
				NewSQLRepository(db),
				42,
				100,
			)

			if !errors.Is(err, tc.expected) {
				t.Fatalf("unexpected result: %v", err)
			}

			if err := mock.ExpectationsWereMet(); err != nil {
				t.Fatal(err)
			}
		})
	}
}

func TestCheckoutAccountFamilyInvalidIdentifiers(t *testing.T) {
	cases := []struct {
		name   string
		userID uint
		planID uint
	}{
		{"missing_user", 0, 100},
		{"missing_plan", 42, 0},
		{"both_missing", 0, 0},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			db, mock, err := sqlmock.New()
			if err != nil {
				t.Fatal(err)
			}
			defer db.Close()

			err = authorizeCheckoutAccount(
				context.Background(),
				NewSQLRepository(db),
				tc.userID,
				tc.planID,
			)

			if !errors.Is(err, ErrIncompatibleSubscriptionFamily) {
				t.Fatalf("unexpected result: %v", err)
			}

			if err := mock.ExpectationsWereMet(); err != nil {
				t.Fatal(err)
			}
		})
	}
}
