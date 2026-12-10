package companyaccounts

import (
	"context"
	"database/sql"
	"errors"
	"testing"

	"github.com/DATA-DOG/go-sqlmock"
)

func TestCompanyOwnerTransactionRejections(t *testing.T) {
	cases := []struct {
		name      string
		role      string
		family    string
		status    string
		requested string
		missing   bool
	}{
		{"solo_to_duo", "cleaner", "solo", "active", "duo", false},
		{"duo_to_team", "cleaner", "duo", "active", "small_team", false},
		{"team_to_company", "cleaner", "small_team", "active", "company", false},
		{"company_to_duo", "company", "company", "active", "duo", false},
		{"household_to_company", "client", "household", "active", "company", false},
		{"business_to_company", "client", "business_client", "active", "company", false},
		{"recruiter_to_company", "recruiter", "recruiter", "active", "company", false},
		{"legacy_to_company", "user", "", "active", "company", false},
		{"admin_to_company", "admin", "", "active", "company", false},
		{"suspended_company", "company", "company", "suspended", "company", false},
		{"suspended_duo", "cleaner", "duo", "suspended", "duo", false},
		{"missing_owner", "", "", "", "company", true},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			db, mock, err := sqlmock.New()
			if err != nil {
				t.Fatal(err)
			}
			defer db.Close()

			repo := &SQLRepository{db: db}

			mock.ExpectBegin()

			query := mock.ExpectQuery(
				"SELECT role, COALESCE.*FOR UPDATE",
			).WithArgs(25)

			if tc.missing {
				query.WillReturnError(sql.ErrNoRows)
			} else {
				query.WillReturnRows(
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
			}

			mock.ExpectRollback()

			company := &Company{
				OwnerID:     25,
				AccountType: tc.requested,
				Name:        "Security fixture",
			}

			err = repo.CreateCompanyWithOwner(
				context.Background(),
				company,
			)

			if !errors.Is(err, ErrForbidden) {
				t.Fatalf("expected forbidden, got %v", err)
			}

			if company.ID != 0 {
				t.Fatal("forbidden company was assigned an ID")
			}

			if err := mock.ExpectationsWereMet(); err != nil {
				t.Fatal(err)
			}
		})
	}
}

func TestCompanyOwnerTransactionDatabaseFailure(t *testing.T) {
	db, mock, err := sqlmock.New()
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()

	repo := &SQLRepository{db: db}

	expected := errors.New("simulated identity lookup failure")

	mock.ExpectBegin()

	mock.ExpectQuery(
		"SELECT role, COALESCE.*FOR UPDATE",
	).WithArgs(25).WillReturnError(expected)

	mock.ExpectRollback()

	err = repo.CreateCompanyWithOwner(
		context.Background(),
		&Company{
			OwnerID:     25,
			AccountType: "company",
			Name:        "Security fixture",
		},
	)

	if !errors.Is(err, expected) {
		t.Fatalf("expected database failure, got %v", err)
	}

	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatal(err)
	}
}
