package jobs

import (
	"context"
	"database/sql"
	"errors"
	"testing"

	"github.com/DATA-DOG/go-sqlmock"
)

func TestPublishingIdentityMatrix(t *testing.T) {
	roles := []string{
		"client", "company", "recruiter",
		"cleaner", "admin", "user", "",
	}

	families := []string{
		"household", "business_client", "company",
		"recruiter", "solo", "duo", "small_team", "",
	}

	statuses := []string{"active", "suspended"}

	expectedRoles := map[string]string{
		"household":       "client",
		"business_client": "client",
		"company":         "company",
		"recruiter":       "recruiter",
		"solo":            "cleaner",
		"duo":             "cleaner",
		"small_team":      "cleaner",
	}

	for _, role := range roles {
		for _, family := range families {
			for _, status := range statuses {
				t.Run(role+"/"+family+"/"+status, func(t *testing.T) {
					expectedRole, exists := expectedRoles[family]
					expected := exists &&
						expectedRole == role &&
						status == "active"

					if validPublishingIdentity(role, family, status) != expected {
						t.Fatal("unexpected publishing identity decision")
					}
				})
			}
		}
	}
}

func TestResolvePublishingFamilyPersonal(t *testing.T) {
	cases := []struct {
		role    string
		family  string
		status  string
		allowed bool
	}{
		{"client", "household", "active", true},
		{"client", "business_client", "active", true},
		{"company", "company", "active", true},
		{"recruiter", "recruiter", "active", true},
		{"cleaner", "solo", "active", true},
		{"cleaner", "duo", "active", true},
		{"cleaner", "small_team", "active", true},
		{"client", "", "active", false},
		{"client", "household", "suspended", false},
		{"admin", "", "active", false},
		{"user", "", "active", false},
		{"client", "company", "active", false},
	}

	for _, tc := range cases {
		t.Run(tc.role+"/"+tc.family+"/"+tc.status, func(t *testing.T) {
			db, mock, err := sqlmock.New()
			if err != nil {
				t.Fatal(err)
			}
			defer db.Close()

			repo := NewSQLRepository(db)

			mock.ExpectQuery("SELECT role, COALESCE").
				WithArgs(25).
				WillReturnRows(
					sqlmock.NewRows([]string{
						"role", "account_family", "account_status",
					}).AddRow(tc.role, tc.family, tc.status),
				)

			family, err := repo.ResolvePublishingFamily(
				context.Background(), 25, nil,
			)

			if tc.allowed {
				if err != nil || family != tc.family {
					t.Fatalf("unexpected result: %q %v", family, err)
				}
			} else if !errors.Is(err, ErrForbidden) || family != "" {
				t.Fatalf("expected forbidden: %q %v", family, err)
			}

			if err := mock.ExpectationsWereMet(); err != nil {
				t.Fatal(err)
			}
		})
	}
}

func TestResolvePublishingFamilyCompany(t *testing.T) {
	cases := []struct {
		name    string
		role    string
		family  string
		status  string
		allowed bool
	}{
		{"company", "company", "company", "active", true},
		{"suspended_owner", "company", "company", "suspended", false},
		{"duo_owner", "cleaner", "duo", "active", false},
		{"legacy_owner", "company", "", "active", false},
		{"wrong_role", "client", "company", "active", false},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			db, mock, err := sqlmock.New()
			if err != nil {
				t.Fatal(err)
			}
			defer db.Close()

			repo := NewSQLRepository(db)
			companyID := uint(8)

			mock.ExpectQuery("SELECT owner.role").
				WithArgs(8, 25).
				WillReturnRows(
					sqlmock.NewRows([]string{
						"role", "account_family", "account_status",
					}).AddRow(tc.role, tc.family, tc.status),
				)

			family, err := repo.ResolvePublishingFamily(
				context.Background(), 25, &companyID,
			)

			if tc.allowed {
				if err != nil || family != "company" {
					t.Fatalf("unexpected result: %q %v", family, err)
				}
			} else if !errors.Is(err, ErrForbidden) || family != "" {
				t.Fatalf("expected forbidden: %q %v", family, err)
			}

			if err := mock.ExpectationsWereMet(); err != nil {
				t.Fatal(err)
			}
		})
	}
}

func TestResolvePublishingFamilyFailures(t *testing.T) {
	sentinel := errors.New("database unavailable")

	cases := []struct {
		name     string
		dbError  error
		expected error
	}{
		{"missing_user", sql.ErrNoRows, ErrForbidden},
		{"database_failure", sentinel, sentinel},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			db, mock, err := sqlmock.New()
			if err != nil {
				t.Fatal(err)
			}
			defer db.Close()

			repo := NewSQLRepository(db)

			mock.ExpectQuery("SELECT role, COALESCE").
				WithArgs(25).
				WillReturnError(tc.dbError)

			family, err := repo.ResolvePublishingFamily(
				context.Background(), 25, nil,
			)

			if family != "" || !errors.Is(err, tc.expected) {
				t.Fatalf("unexpected result: %q %v", family, err)
			}

			if err := mock.ExpectationsWereMet(); err != nil {
				t.Fatal(err)
			}
		})
	}
}
