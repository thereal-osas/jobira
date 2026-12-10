package reputation

import (
	"context"
	"errors"
	"regexp"
	"testing"
	"time"

	"github.com/DATA-DOG/go-sqlmock"
)

func TestSQLCredentialRepository_CleanerBatch(t *testing.T) {
	db, mock, err := sqlmock.New()
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()

	repo := NewSQLCredentialRepository(db)
	expiry := time.Now().Add(24 * time.Hour).UTC()

	mock.ExpectQuery(regexp.QuoteMeta(
		"SELECT user_id, verification_type, status, expires_at, company_id",
	)).
		WithArgs(uint(10), uint(20)).
		WillReturnRows(
			sqlmock.NewRows([]string{
				"user_id",
				"verification_type",
				"status",
				"expires_at",
				"company_id",
			}).
				AddRow(10, "insurance", "approved", expiry, nil).
				AddRow(20, "utr_check", "approved", nil, nil),
		)

	result, err := repo.GetCleanerCredentialsBatch(
		context.Background(),
		[]uint{10, 20},
	)
	if err != nil {
		t.Fatal(err)
	}

	if len(result[10]) != 1 || len(result[20]) != 1 {
		t.Fatalf("unexpected cleaner credentials: %+v", result)
	}

	if result[10][0].ExpiresAt == nil {
		t.Fatal("expected insurance expiry")
	}

	if result[20][0].ExpiresAt != nil {
		t.Fatal("expected nil UTR expiry")
	}

	if result[10][0].CompanyID != nil {
		t.Fatal("cleaner credential incorrectly linked to company")
	}

	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatal(err)
	}
}

func TestSQLCredentialRepository_CompanyBatch(t *testing.T) {
	db, mock, err := sqlmock.New()
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()

	repo := NewSQLCredentialRepository(db)
	expiry := time.Now().Add(24 * time.Hour).UTC()

	mock.ExpectQuery(regexp.QuoteMeta(
		"SELECT company_id, verification_type, status, expires_at",
	)).
		WithArgs(uint(30), uint(40)).
		WillReturnRows(
			sqlmock.NewRows([]string{
				"company_id",
				"verification_type",
				"status",
				"expires_at",
			}).
				AddRow(30, "business_registration", "approved", nil).
				AddRow(40, "insurance", "approved", expiry),
		)

	result, err := repo.GetCompanyCredentialsBatch(
		context.Background(),
		[]uint{30, 40},
	)
	if err != nil {
		t.Fatal(err)
	}

	if len(result[30]) != 1 || len(result[40]) != 1 {
		t.Fatalf("unexpected company credentials: %+v", result)
	}

	if result[30][0].CompanyID == nil ||
		*result[30][0].CompanyID != 30 {
		t.Fatal("incorrect company ownership")
	}

	if result[30][0].ExpiresAt != nil {
		t.Fatal("unexpected business registration expiry")
	}

	if result[40][0].ExpiresAt == nil {
		t.Fatal("expected insurance expiry")
	}

	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatal(err)
	}
}

func TestSQLCredentialRepository_EmptyBatches(t *testing.T) {
	db, mock, err := sqlmock.New()
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()

	repo := NewSQLCredentialRepository(db)

	cleaners, err := repo.GetCleanerCredentialsBatch(
		context.Background(), nil,
	)
	if err != nil || len(cleaners) != 0 {
		t.Fatalf("unexpected cleaner result: %v, %v", cleaners, err)
	}

	companies, err := repo.GetCompanyCredentialsBatch(
		context.Background(), nil,
	)
	if err != nil || len(companies) != 0 {
		t.Fatalf("unexpected company result: %v, %v", companies, err)
	}

	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatal(err)
	}
}

func TestSQLCredentialRepository_QueryErrors(t *testing.T) {
	tests := []struct {
		name    string
		company bool
	}{
		{"cleaner", false},
		{"company", true},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			db, mock, err := sqlmock.New()
			if err != nil {
				t.Fatal(err)
			}
			defer db.Close()

			repo := NewSQLCredentialRepository(db)
			expected := errors.New("database unavailable")

			query := "SELECT user_id, verification_type"
			if tc.company {
				query = "SELECT company_id, verification_type"
			}

			mock.ExpectQuery(regexp.QuoteMeta(query)).
				WithArgs(uint(10)).
				WillReturnError(expected)

			if tc.company {
				_, err = repo.GetCompanyCredentialsBatch(
					context.Background(), []uint{10},
				)
			} else {
				_, err = repo.GetCleanerCredentialsBatch(
					context.Background(), []uint{10},
				)
			}

			if !errors.Is(err, expected) {
				t.Fatalf("expected database error, got %v", err)
			}

			if err := mock.ExpectationsWereMet(); err != nil {
				t.Fatal(err)
			}
		})
	}
}
