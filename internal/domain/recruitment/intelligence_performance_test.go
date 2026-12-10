package recruitment

import (
	"context"
	"database/sql"
	"errors"
	"math"
	"testing"

	"github.com/DATA-DOG/go-sqlmock"
)

func TestRecruitmentPerformanceAcceptance(t *testing.T) {
	ctx := context.Background()

	const ownerQuery = `(?s)SELECT c.owner_id.*c.id = \$1.*c.owner_id = \$2.*c.account_type = 'recruiter'.*owner.account_status = 'active'`

	const vacancyQuery = `(?s)WITH recruitment_jobs AS.*company_id = \$1.*job_purpose = 'recruitment'.*listing_type = 'job'.*h.hiring_company_id = \$1.*h.status = 'confirmed'.*a.status IN \('accepted','completed'\).*OR a.confirmed`

	const recentQuery = `(?s)SELECT.*a.created_at.*INTERVAL '30 days'.*h.status = 'confirmed'.*h.confirmed_at.*INTERVAL '30 days'.*j.company_id = \$1`

	t.Run("01_multiple_vacancy_progress", func(t *testing.T) {
		var result RecruitmentPerformance

		result.addListing(RecruitmentVacancyProgress{
			JobID:             1,
			Status:            "open",
			TotalVacancies:    5,
			FilledVacancies:   2,
			TotalApplications: 8,
			ConfirmedHires:    1,
		})

		if result.TotalVacancies != 5 ||
			result.FilledVacancies != 2 ||
			result.RemainingVacancies != 3 ||
			result.OpenRemainingVacancies != 3 ||
			result.Listings[0].RemainingVacancies != 3 {
			t.Fatalf("Incorrect vacancy progress: %+v", result)
		}
	})

	t.Run("02_fully_allocated_listing", func(t *testing.T) {
		var result RecruitmentPerformance

		result.addListing(RecruitmentVacancyProgress{
			Status:          "closed",
			TotalVacancies:  3,
			FilledVacancies: 3,
		})

		if result.FullyAllocatedListings != 1 ||
			result.RemainingVacancies != 0 ||
			result.OpenRemainingVacancies != 0 {
			t.Fatalf("Incorrect full listing: %+v", result)
		}
	})

	t.Run("03_closed_and_paused_capacity", func(t *testing.T) {
		var result RecruitmentPerformance

		for _, status := range []string{"closed", "paused"} {
			result.addListing(RecruitmentVacancyProgress{
				Status:          status,
				TotalVacancies:  4,
				FilledVacancies: 1,
			})
		}

		if result.RemainingVacancies != 6 ||
			result.OpenRemainingVacancies != 0 {
			t.Fatalf("Unavailable capacity counted as open: %+v", result)
		}
	})

	t.Run("04_accepted_versus_confirmed_hires", func(t *testing.T) {
		var result RecruitmentPerformance

		result.addListing(RecruitmentVacancyProgress{
			TotalVacancies:    5,
			FilledVacancies:   4,
			TotalApplications: 10,
			ConfirmedHires:    2,
		})

		result.calculateRates()

		if result.FilledVacancies != 4 ||
			result.ConfirmedHires != 2 ||
			result.VacancyFillPercent != 80 ||
			result.ApplicationToHirePercent != 20 {
			t.Fatalf("Acceptance confused with hiring: %+v", result)
		}
	})

	t.Run("05_conversion_precision", func(t *testing.T) {
		value := recruitmentPercentage(1, 3)

		if math.Abs(value-33.3333333333) > 0.000001 {
			t.Fatalf("Incorrect conversion: %f", value)
		}
	})

	t.Run("06_empty_and_invalid_denominators", func(t *testing.T) {
		for _, values := range [][2]int64{
			{0, 0}, {1, 0}, {-1, 5}, {1, -5}, {0, 5},
		} {
			if recruitmentPercentage(values[0], values[1]) != 0 {
				t.Fatalf("Invalid percentage: %v", values)
			}
		}
	})

	t.Run("07_defensive_capacity_boundaries", func(t *testing.T) {
		var result RecruitmentPerformance

		result.addListing(RecruitmentVacancyProgress{
			TotalVacancies:  2,
			FilledVacancies: 3,
		})

		result.calculateRates()

		if result.RemainingVacancies != 0 ||
			result.VacancyFillPercent != 100 {
			t.Fatalf("Invalid capacity boundary: %+v", result)
		}
	})

	t.Run("08_invalid_identifiers_and_owner_authorization", func(t *testing.T) {
		repo := NewSQLRepository(nil)

		_, err := repo.GetRecruitmentPerformance(ctx, 0, 1)

		if !errors.Is(err, ErrInvalidOutcome) {
			t.Fatal(err)
		}

		db, mock, err := sqlmock.New()
		if err != nil {
			t.Fatal(err)
		}
		defer db.Close()

		mock.ExpectBegin()

		mock.ExpectQuery(ownerQuery).
			WithArgs(10, 2).
			WillReturnError(sql.ErrNoRows)

		mock.ExpectRollback()

		_, err = NewSQLRepository(db).
			GetRecruitmentPerformance(ctx, 10, 2)

		if !errors.Is(err, ErrHiringForbidden) {
			t.Fatalf("Unauthorized workspace access: %v", err)
		}

		if err := mock.ExpectationsWereMet(); err != nil {
			t.Fatal(err)
		}
	})

	t.Run("09_repository_vacancy_and_recent_activity", func(t *testing.T) {
		db, mock, err := sqlmock.New()
		if err != nil {
			t.Fatal(err)
		}
		defer db.Close()

		mock.ExpectBegin()

		mock.ExpectQuery(ownerQuery).
			WithArgs(10, 1).
			WillReturnRows(
				sqlmock.NewRows([]string{"owner_id"}).
					AddRow(1),
			)

		mock.ExpectQuery(vacancyQuery).
			WithArgs(10).
			WillReturnRows(
				sqlmock.NewRows([]string{
					"id", "title", "status", "capacity",
					"filled", "applications", "hires",
				}).
					AddRow(1, "Cleaner Recruitment", "open", 5, 2, 8, 1).
					AddRow(2, "Team Recruitment", "closed", 3, 3, 6, 3).
					AddRow(3, "Office Recruitment", "paused", 4, 1, 2, 0),
			)

		mock.ExpectQuery(recentQuery).
			WithArgs(10).
			WillReturnRows(
				sqlmock.NewRows([]string{
					"recent_applications", "recent_hires",
				}).AddRow(7, 2),
			)

		mock.ExpectCommit()

		result, err := NewSQLRepository(db).
			GetRecruitmentPerformance(ctx, 10, 1)

		if err != nil ||
			result.TotalVacancies != 12 ||
			result.FilledVacancies != 6 ||
			result.RemainingVacancies != 6 ||
			result.OpenRemainingVacancies != 3 ||
			result.TotalApplications != 16 ||
			result.ConfirmedHires != 4 ||
			result.FullyAllocatedListings != 1 ||
			result.ApplicationsLast30Days != 7 ||
			result.ConfirmedHiresLast30Days != 2 ||
			result.VacancyFillPercent != 50 ||
			result.ApplicationToHirePercent != 25 ||
			len(result.Listings) != 3 {
			t.Fatalf("Incorrect performance: %+v %v", result, err)
		}

		if err := mock.ExpectationsWereMet(); err != nil {
			t.Fatal(err)
		}
	})

	t.Run("10_database_failure_propagation", func(t *testing.T) {
		db, mock, err := sqlmock.New()
		if err != nil {
			t.Fatal(err)
		}
		defer db.Close()

		failure := errors.New("database unavailable")

		mock.ExpectBegin()

		mock.ExpectQuery(ownerQuery).
			WithArgs(10, 1).
			WillReturnRows(
				sqlmock.NewRows([]string{"owner_id"}).
					AddRow(1),
			)

		mock.ExpectQuery(vacancyQuery).
			WithArgs(10).
			WillReturnError(failure)

		mock.ExpectRollback()

		_, err = NewSQLRepository(db).
			GetRecruitmentPerformance(ctx, 10, 1)

		if !errors.Is(err, failure) {
			t.Fatalf("Database failure suppressed: %v", err)
		}

		if err := mock.ExpectationsWereMet(); err != nil {
			t.Fatal(err)
		}
	})
}
