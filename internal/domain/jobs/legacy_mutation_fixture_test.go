package jobs

import (
	"context"
	"testing"
	"time"

	"github.com/DATA-DOG/go-sqlmock"
	"github.com/rodrigueghenda/jobira/internal/security/identity"
)

func legacyMutationContext() context.Context {
	return identity.WithUser(
		context.Background(),
		identity.UserIdentity{
			UserID: 7,
			Role:   "client",
		},
	)
}

func legacyMutationJob(id uint) *Job {
	return &Job{
		ID:          id,
		ClientID:    7,
		Title:       "Updated title",
		Description: "Updated description",
		Location:    "London",
		JobType:     "domestic",
		ListingType: "shift",
		JobPurpose:  "personal_cleaning",
		Budget:      100,
		Status:      StatusOpen,
		UpdatedAt:   time.Now().UTC().Truncate(time.Microsecond),
	}
}

func expectLegacyJobLookup(
	mock sqlmock.Sqlmock,
	job *Job,
) *sqlmock.ExpectedQuery {
	return mock.ExpectQuery(
		`SELECT[\s\S]*FROM jobs\s+WHERE id = \$1\s+LIMIT 1`,
	).WithArgs(job.ID)
}

func legacyLookupRows(job *Job) *sqlmock.Rows {
	return sqlmock.NewRows([]string{
		"id", "client_id", "company_id", "property_id",
		"title", "description", "location",
		"latitude", "longitude", "job_type",
		"listing_type", "job_purpose", "requires_right_to_work", "vacancy_count", "filled_vacancies", "budget",
		"status", "created_at", "updated_at",
	}).AddRow(
		job.ID, job.ClientID, nil, job.PropertyID,
		job.Title, job.Description, job.Location,
		nil, nil, job.JobType,
		job.ListingType, job.JobPurpose, job.RequiresRightToWork, normalizedVacancyCount(job.VacancyCount), job.FilledVacancies, job.Budget,
		job.Status, job.UpdatedAt.Add(-time.Hour),
		job.UpdatedAt,
	)
}

func expectLegacyMutationLock(
	mock sqlmock.Sqlmock,
	id uint,
) *sqlmock.ExpectedQuery {
	return mock.ExpectQuery(
		`SELECT id, client_id, company_id,\s+property_id,[\s\S]*FROM jobs\s+WHERE id = \$1\s+FOR UPDATE`,
	).WithArgs(id)
}

func legacyMutationLockRows(job *Job) *sqlmock.Rows {
	return sqlmock.NewRows([]string{
		"id", "client_id", "company_id",
		"property_id", "job_purpose",
		"job_type", "listing_type",
		"status", "updated_at",
	}).AddRow(
		job.ID, job.ClientID, nil,
		job.PropertyID, job.JobPurpose,
		job.JobType, job.ListingType,
		job.Status, job.UpdatedAt,
	)
}

func expectLegacyActor(mock sqlmock.Sqlmock) {
	mock.ExpectQuery(
		`SELECT role, account_status\s+FROM users\s+WHERE id = \$1\s+FOR SHARE`,
	).WithArgs(uint(7)).WillReturnRows(
		sqlmock.NewRows([]string{
			"role", "account_status",
		}).AddRow("client", "active"),
	)
}

func expectLegacyPublishing(
	mock sqlmock.Sqlmock,
	propertyID *uint,
) {
	mock.ExpectQuery(
		`SELECT role, COALESCE\(account_family, ''\), account_status\s+FROM users\s+WHERE id = \$1\s+FOR SHARE`,
	).WithArgs(uint(7)).WillReturnRows(
		sqlmock.NewRows([]string{
			"role", "account_family", "account_status",
		}).AddRow("client", "household", "active"),
	)

	if propertyID != nil {
		mock.ExpectQuery(
			`SELECT property_type, COALESCE\(property_purpose, ''\)[\s\S]*FROM property_profiles[\s\S]*FOR SHARE`,
		).WithArgs(
			*propertyID, nil, uint(7),
		).WillReturnRows(
			sqlmock.NewRows([]string{
				"property_type", "property_purpose",
			}).AddRow("house", "personal_cleaning"),
		)
	}
}

func expectLegacyUpdateTransaction(
	mock sqlmock.Sqlmock,
	persisted *Job,
	candidate *Job,
) {
	expectLegacyJobLookup(mock, persisted).
		WillReturnRows(legacyLookupRows(persisted))

	mock.ExpectBegin()

	expectLegacyMutationLock(mock, persisted.ID).
		WillReturnRows(legacyMutationLockRows(persisted))

	expectLegacyActor(mock)

	expectLegacyPublishing(mock, candidate.PropertyID)
}

func assertLegacyMutationExpectations(
	t *testing.T,
	mock sqlmock.Sqlmock,
) {
	t.Helper()

	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatalf("unmet transaction expectations: %v", err)
	}
}
