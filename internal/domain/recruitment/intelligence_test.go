package recruitment

import (
	"context"
	"database/sql"
	"errors"
	"testing"

	"github.com/DATA-DOG/go-sqlmock"
)

func TestRecruitmentIntelligenceAcceptance(t *testing.T) {
	ctx := context.Background()

	const ownerQuery = `(?s)SELECT c.owner_id, c.name.*c.id = \$1.*c.owner_id = \$2.*c.account_type = 'recruiter'.*owner.role = 'recruiter'.*owner.account_family = 'recruiter'.*owner.account_status = 'active'`

	const listingQuery = `(?s)SELECT COUNT\(\*\).*FROM jobs.*company_id = \$1.*job_purpose = 'recruitment'.*listing_type = 'job'`

	const applicationQuery = `(?s)SELECT COUNT\(\*\).*COUNT\(DISTINCT a.cleaner_id\).*FROM applications a.*j.company_id = \$1.*j.job_purpose = 'recruitment'.*j.listing_type = 'job'`

	const pipelineQuery = `(?s)SELECT a.status, COUNT\(\*\).*j.company_id = \$1.*j.job_purpose = 'recruitment'.*j.listing_type = 'job'.*GROUP BY a.status`

	const hireQuery = `(?s)SELECT COUNT\(DISTINCT h.application_id\).*a.job_id = h.job_id.*a.cleaner_id = h.candidate_id.*h.hiring_company_id = \$1.*j.company_id = \$1.*j.job_purpose = 'recruitment'.*h.status = 'confirmed'`

	t.Run("01_invalid_identifiers", func(t *testing.T) {
		repo := NewSQLRepository(nil)

		for _, ids := range [][2]uint{
			{0, 1}, {1, 0}, {0, 0},
		} {
			_, err := repo.GetRecruitmentIntelligence(
				ctx, ids[0], ids[1],
			)

			if !errors.Is(err, ErrInvalidOutcome) {
				t.Fatalf("Invalid identifiers accepted: %v", err)
			}
		}
	})

	t.Run("02_recruiter_owner_authorization", func(t *testing.T) {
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
			GetRecruitmentIntelligence(ctx, 10, 2)

		if !errors.Is(err, ErrHiringForbidden) {
			t.Fatalf("Unauthorized access: %v", err)
		}

		if err := mock.ExpectationsWereMet(); err != nil {
			t.Fatal(err)
		}
	})

	t.Run("03_dashboard_pipeline_and_confirmed_hires", func(t *testing.T) {
		db, mock, err := sqlmock.New()
		if err != nil {
			t.Fatal(err)
		}
		defer db.Close()

		mock.ExpectBegin()

		mock.ExpectQuery(ownerQuery).
			WithArgs(10, 1).
			WillReturnRows(
				sqlmock.NewRows([]string{"owner_id", "name"}).
					AddRow(1, "Recruitment Agency"),
			)

		mock.ExpectQuery(listingQuery).
			WithArgs(10).
			WillReturnRows(
				sqlmock.NewRows([]string{
					"total", "open", "paused", "closed",
				}).AddRow(5, 3, 1, 1),
			)

		mock.ExpectQuery(applicationQuery).
			WithArgs(10).
			WillReturnRows(
				sqlmock.NewRows([]string{
					"total", "unique", "viewed", "accepted",
				}).AddRow(12, 9, 8, 3),
			)

		mock.ExpectQuery(pipelineQuery).
			WithArgs(10).
			WillReturnRows(
				sqlmock.NewRows([]string{"status", "count"}).
					AddRow("pending", 5).
					AddRow("accepted", 3).
					AddRow("rejected", 2).
					AddRow("withdrawn", 2),
			)

		mock.ExpectQuery(hireQuery).
			WithArgs(10).
			WillReturnRows(
				sqlmock.NewRows([]string{"count"}).
					AddRow(2),
			)

		mock.ExpectCommit()

		result, err := NewSQLRepository(db).
			GetRecruitmentIntelligence(ctx, 10, 1)

		if err != nil ||
			result.CompanyID != 10 ||
			result.OwnerID != 1 ||
			result.TotalListings != 5 ||
			result.OpenListings != 3 ||
			result.PausedListings != 1 ||
			result.ClosedListings != 1 ||
			result.TotalApplications != 12 ||
			result.UniqueApplicants != 9 ||
			result.ViewedApplications != 8 ||
			result.AcceptedApplications != 3 ||
			result.ConfirmedHires != 2 ||
			result.ApplicationPipeline["pending"] != 5 ||
			result.ApplicationPipeline["withdrawn"] != 2 ||
			result.ApplicationPipeline["rejected"] != 2 ||
			result.ApplicationPipeline["accepted"] != 3 {
			t.Fatalf("Incorrect recruitment intelligence: %+v %v",
				result, err)
		}

		if err := mock.ExpectationsWereMet(); err != nil {
			t.Fatal(err)
		}
	})

	t.Run("04_empty_workspace", func(t *testing.T) {
		db, mock, err := sqlmock.New()
		if err != nil {
			t.Fatal(err)
		}
		defer db.Close()

		mock.ExpectBegin()

		mock.ExpectQuery(ownerQuery).
			WithArgs(20, 3).
			WillReturnRows(
				sqlmock.NewRows([]string{"owner_id", "name"}).
					AddRow(3, "New Agency"),
			)

		mock.ExpectQuery(listingQuery).
			WithArgs(20).
			WillReturnRows(
				sqlmock.NewRows([]string{
					"total", "open", "paused", "closed",
				}).AddRow(0, 0, 0, 0),
			)

		mock.ExpectQuery(applicationQuery).
			WithArgs(20).
			WillReturnRows(
				sqlmock.NewRows([]string{
					"total", "unique", "viewed", "accepted",
				}).AddRow(0, 0, 0, 0),
			)

		mock.ExpectQuery(pipelineQuery).
			WithArgs(20).
			WillReturnRows(
				sqlmock.NewRows([]string{"status", "count"}),
			)

		mock.ExpectQuery(hireQuery).
			WithArgs(20).
			WillReturnRows(
				sqlmock.NewRows([]string{"count"}).
					AddRow(0),
			)

		mock.ExpectCommit()

		result, err := NewSQLRepository(db).
			GetRecruitmentIntelligence(ctx, 20, 3)

		if err != nil ||
			result.TotalListings != 0 ||
			result.TotalApplications != 0 ||
			result.ConfirmedHires != 0 ||
			result.ApplicationPipeline == nil ||
			len(result.ApplicationPipeline) != 0 {
			t.Fatalf("Incorrect empty dashboard: %+v %v",
				result, err)
		}

		if err := mock.ExpectationsWereMet(); err != nil {
			t.Fatal(err)
		}
	})

	t.Run("05_database_failure_propagation", func(t *testing.T) {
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
				sqlmock.NewRows([]string{"owner_id", "name"}).
					AddRow(1, "Recruitment Agency"),
			)

		mock.ExpectQuery(listingQuery).
			WithArgs(10).
			WillReturnError(failure)

		mock.ExpectRollback()

		_, err = NewSQLRepository(db).
			GetRecruitmentIntelligence(ctx, 10, 1)

		if !errors.Is(err, failure) {
			t.Fatalf("Database error suppressed: %v", err)
		}

		if err := mock.ExpectationsWereMet(); err != nil {
			t.Fatal(err)
		}
	})
}
