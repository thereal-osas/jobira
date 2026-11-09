package recruitment

import (
	"context"
	"database/sql"
	"errors"
	"regexp"
	"testing"
	"time"

	"github.com/DATA-DOG/go-sqlmock"
)

func TestConfirmAcceptedHireSuccess(t *testing.T) {
	db, mock, err := sqlmock.New()
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()

	repo := NewSQLRepository(db)
	now := time.Now().UTC()

	rows := sqlmock.NewRows([]string{
		"id",
		"application_id",
		"job_id",
		"hiring_company_id",
		"candidate_id",
		"employment_type",
		"status",
		"confirmed_by",
		"confirmed_at",
		"created_at",
		"updated_at",
	}).AddRow(
		101,
		25,
		40,
		7,
		80,
		"full_time",
		"confirmed",
		12,
		now,
		now,
		now,
	)

	mock.ExpectQuery(
		regexp.QuoteMeta("INSERT INTO recruitment_hiring_outcomes"),
	).
		WithArgs(
			uint(25),
			uint(7),
			uint(12),
			EmploymentFullTime,
		).
		WillReturnRows(rows)

	outcome, err := repo.ConfirmAcceptedHire(
		context.Background(),
		25,
		7,
		12,
		EmploymentFullTime,
	)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	if outcome.ID != 101 {
		t.Fatalf("expected outcome ID 101, got %d", outcome.ID)
	}

	if outcome.Status != StatusConfirmed {
		t.Fatalf("expected confirmed status, got %s", outcome.Status)
	}

	if outcome.ConfirmedBy == nil || *outcome.ConfirmedBy != 12 {
		t.Fatalf("unexpected confirming user: %v", outcome.ConfirmedBy)
	}

	if !outcome.EligibleForHiringXP() {
		t.Fatal("confirmed hire should be eligible for hiring XP")
	}

	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatal(err)
	}
}

func TestConfirmAcceptedHireNotConfirmable(t *testing.T) {
	tests := []string{
		"duplicate confirmation",
		"application not accepted",
		"wrong hiring company",
		"unauthorised actor",
		"non recruitment listing",
	}

	for _, name := range tests {
		t.Run(name, func(t *testing.T) {
			db, mock, err := sqlmock.New()
			if err != nil {
				t.Fatal(err)
			}
			defer db.Close()

			repo := NewSQLRepository(db)

			mock.ExpectQuery(
				regexp.QuoteMeta("INSERT INTO recruitment_hiring_outcomes"),
			).
				WithArgs(
					uint(25),
					uint(7),
					uint(12),
					EmploymentFullTime,
				).
				WillReturnError(sql.ErrNoRows)

			_, err = repo.ConfirmAcceptedHire(
				context.Background(),
				25,
				7,
				12,
				EmploymentFullTime,
			)

			if !errors.Is(err, ErrHireNotConfirmable) {
				t.Fatalf(
					"expected ErrHireNotConfirmable, got %v",
					err,
				)
			}

			if err := mock.ExpectationsWereMet(); err != nil {
				t.Fatal(err)
			}
		})
	}
}

func TestConfirmAcceptedHireInvalidInput(t *testing.T) {
	db, mock, err := sqlmock.New()
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()

	repo := NewSQLRepository(db)

	tests := []struct {
		name           string
		applicationID  uint
		companyID      uint
		actorID        uint
		employmentType EmploymentType
	}{
		{"missing application", 0, 7, 12, EmploymentFullTime},
		{"missing company", 25, 0, 12, EmploymentFullTime},
		{"missing actor", 25, 7, 0, EmploymentFullTime},
		{"invalid employment type", 25, 7, 12, EmploymentType("shift")},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			_, err := repo.ConfirmAcceptedHire(
				context.Background(),
				tt.applicationID,
				tt.companyID,
				tt.actorID,
				tt.employmentType,
			)

			if !errors.Is(err, ErrInvalidOutcome) {
				t.Fatalf("expected ErrInvalidOutcome, got %v", err)
			}
		})
	}

	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatal(err)
	}
}

func TestConfirmAcceptedHireDatabaseError(t *testing.T) {
	db, mock, err := sqlmock.New()
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()

	repo := NewSQLRepository(db)
	databaseErr := errors.New("database unavailable")

	mock.ExpectQuery(
		regexp.QuoteMeta("INSERT INTO recruitment_hiring_outcomes"),
	).
		WithArgs(
			uint(25),
			uint(7),
			uint(12),
			EmploymentFullTime,
		).
		WillReturnError(databaseErr)

	_, err = repo.ConfirmAcceptedHire(
		context.Background(),
		25,
		7,
		12,
		EmploymentFullTime,
	)

	if !errors.Is(err, databaseErr) {
		t.Fatalf("expected database error, got %v", err)
	}

	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatal(err)
	}
}
