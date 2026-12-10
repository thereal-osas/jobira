package subscriptionaccess

import (
	"context"
	"database/sql"
	"errors"
	"testing"

	"github.com/DATA-DOG/go-sqlmock"
)

func TestPassportMediaAccess(t *testing.T) {
	ctx := context.Background()

	cases := []struct {
		name       string
		role       string
		family     string
		status     string
		tier       string
		denied     bool
		queryError bool
	}{
		{
			name:   "01_solo_standard",
			role:   "cleaner",
			family: "solo",
			status: "active",
			tier:   "standard",
		},
		{
			name:   "02_duo_premium",
			role:   "cleaner",
			family: "duo",
			status: "active",
			tier:   "premium",
		},
		{
			name:   "03_small_team_standard",
			role:   "cleaner",
			family: "small_team",
			status: "active",
			tier:   "standard",
		},
		{
			name:   "04_company_premium",
			role:   "company",
			family: "company",
			status: "active",
			tier:   "premium",
		},
		{
			name:   "05_household_denied",
			role:   "client",
			family: "household",
			status: "active",
			denied: true,
		},
		{
			name:   "06_business_client_denied",
			role:   "client",
			family: "business_client",
			status: "active",
			denied: true,
		},
		{
			name:   "07_recruiter_denied",
			role:   "recruiter",
			family: "recruiter",
			status: "active",
			denied: true,
		},
		{
			name:   "08_suspended_account_denied",
			role:   "cleaner",
			family: "solo",
			status: "suspended",
			denied: true,
		},
		{
			name:   "09_mismatched_role_family_denied",
			role:   "cleaner",
			family: "company",
			status: "active",
			denied: true,
		},
		{
			name:       "10_database_error_fails_closed",
			role:       "cleaner",
			family:     "solo",
			status:     "active",
			queryError: true,
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			db, mock, err := sqlmock.New()
			if err != nil {
				t.Fatal(err)
			}
			defer db.Close()

			mock.ExpectBegin()

			tx, err := db.BeginTx(ctx, nil)
			if err != nil {
				t.Fatal(err)
			}

			mock.ExpectQuery("SELECT role, COALESCE").
				WithArgs(uint(100)).
				WillReturnRows(
					sqlmock.NewRows([]string{
						"role",
						"account_family",
						"account_status",
					}).AddRow(
						tc.role,
						tc.family,
						tc.status,
					),
				)

			if !tc.denied {
				query := mock.ExpectQuery(
					"SELECT sp.subscription_tier",
				).WithArgs(
					uint(100),
					tc.role,
					tc.family,
				)

				if tc.queryError {
					query.WillReturnError(
						errors.New("database unavailable"),
					)
				} else {
					query.WillReturnRows(
						sqlmock.NewRows([]string{
							"subscription_tier",
						}).AddRow(tc.tier),
					)
				}
			}

			resolver := PassportMediaAccessResolver{}

			tier, err := resolver.ResolvePassportMediaTier(
				ctx,
				tx,
				100,
			)

			if tc.denied || tc.queryError {
				if err == nil || tier != "" {
					t.Errorf(
						"expected denial, got tier=%q err=%v",
						tier,
						err,
					)
				}
			} else if err != nil || tier != tc.tier {
				t.Errorf(
					"expected tier=%q, got tier=%q err=%v",
					tc.tier,
					tier,
					err,
				)
			}

			mock.ExpectRollback()

			if err := tx.Rollback(); err != nil &&
				!errors.Is(err, sql.ErrTxDone) {
				t.Fatal(err)
			}

			if err := mock.ExpectationsWereMet(); err != nil {
				t.Fatal(err)
			}
		})
	}
}
