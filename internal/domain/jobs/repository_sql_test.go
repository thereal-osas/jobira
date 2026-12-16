package jobs

import (
	"context"
	"database/sql"
	"errors"
	"regexp"
	"testing"
	"time"

	"github.com/DATA-DOG/go-sqlmock"
)

func newJobsSQLMock(t *testing.T) (*sql.DB, sqlmock.Sqlmock) {
	t.Helper()

	db, mock, err := sqlmock.New()
	if err != nil {
		t.Fatalf("create sqlmock: %v", err)
	}

	t.Cleanup(func() {
		_ = db.Close()
	})

	return db, mock
}

func TestNewSQLRepository(t *testing.T) {
	db, _ := newJobsSQLMock(t)

	repo := NewSQLRepository(db)

	if repo == nil {
		t.Fatal("expected repository")
	}

	if repo.db != db {
		t.Fatal("expected database to be assigned")
	}
}

func TestSQLRepository_Create_Success(t *testing.T) {
	db, mock := newJobsSQLMock(t)
	repo := NewSQLRepository(db)

	job := &Job{
		ClientID:    5,
		Title:       "Cleaner needed",
		Description: "Clean a flat",
		Location:    "London",
		JobType:     "domestic",
		JobPurpose:  "personal_cleaning",
		ListingType: "shift",
		Budget:      80,
	}

	mock.ExpectBegin()
	expectCreationIdentity(mock, job.ClientID, "household")
	mock.ExpectQuery(regexp.QuoteMeta(`
	INSERT INTO jobs (
		client_id,
		company_id,
		property_id,
		title,
		description,
		location,
		latitude,
		longitude,
		job_type,
		listing_type,
		budget,
		status,
		created_at,
		updated_at,
		reposted_from_job_id,
		idempotency_key,
		idempotency_request_hash, job_purpose, vacancy_count, requires_right_to_work
	)
	VALUES (
		$1, $2, $3, $4, $5, $6, $7, $8,
		$9, $10, $11, $12, $13, $14, $15, $16, $17, NULLIF($18, ''), $19, $20
	)
	RETURNING id
	`)).
		WithArgs(
			job.ClientID,
			job.CompanyID,
			job.PropertyID,
			job.Title,
			job.Description,
			job.Location,
			job.Latitude,
			job.Longitude,
			job.JobType,
			job.ListingType,
			job.Budget,
			"open",
			sqlmock.AnyArg(),
			sqlmock.AnyArg(),
			job.RepostedFromJobID,
			job.IdempotencyKey,
			job.IdempotencyRequestHash,
			job.JobPurpose, 1,
			false,
		).
		WillReturnRows(
			sqlmock.NewRows([]string{"id"}).AddRow(12),
		)

	mock.ExpectCommit()

	err := repo.Create(context.Background(), job)
	if err != nil {
		t.Fatalf("expected no error, got %v", err)
	}

	if job.ID != 12 {
		t.Fatalf("expected ID 12, got %d", job.ID)
	}

	if job.Status != "open" {
		t.Fatalf("expected open status, got %q", job.Status)
	}

	if job.CreatedAt.IsZero() {
		t.Fatal("expected created_at to be populated")
	}

	if job.UpdatedAt.IsZero() {
		t.Fatal("expected updated_at to be populated")
	}

	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatalf("unmet expectations: %v", err)
	}
}

func TestSQLRepository_Create_Error(t *testing.T) {
	db, mock := newJobsSQLMock(t)
	repo := NewSQLRepository(db)

	expected := errors.New("insert failed")

	job := &Job{
		ClientID:    5,
		Title:       "Cleaner needed",
		Description: "Clean a flat",
		Location:    "London",
		JobType:     "domestic",
		JobPurpose:  "personal_cleaning",
		ListingType: "shift",
		Budget:      80,
	}

	mock.ExpectBegin()
	expectCreationIdentity(mock, job.ClientID, "household")
	mock.ExpectQuery("INSERT INTO jobs").
		WithArgs(
			job.ClientID,
			job.CompanyID,
			job.PropertyID,
			job.Title,
			job.Description,
			job.Location,
			job.Latitude,
			job.Longitude,
			job.JobType,
			job.ListingType,
			job.Budget,
			"open",
			sqlmock.AnyArg(),
			sqlmock.AnyArg(),
			job.RepostedFromJobID,
			job.IdempotencyKey,
			job.IdempotencyRequestHash,
			job.JobPurpose, 1,
			false,
		).
		WillReturnError(expected)

	mock.ExpectRollback()

	err := repo.Create(context.Background(), job)

	if !errors.Is(err, expected) {
		t.Fatalf("expected %v, got %v", expected, err)
	}

	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatalf("unmet expectations: %v", err)
	}
}

func TestSQLRepository_GetByID_Success(t *testing.T) {
	db, mock := newJobsSQLMock(t)
	repo := NewSQLRepository(db)

	now := time.Now()

	rows := sqlmock.NewRows([]string{
		"id",
		"client_id",
		"company_id",
		"property_id",
		"title",
		"description",
		"location",
		"latitude",
		"longitude",
		"job_type",
		"listing_type", "job_purpose", "requires_right_to_work", "vacancy_count", "filled_vacancies",
		"budget",
		"status",
		"created_at",
		"updated_at",
	}).AddRow(
		12,
		5,
		nil,
		nil,
		"Cleaner needed",
		"Clean a flat",
		"London",
		nil,
		nil,
		"domestic",
		"shift",
		"", false, 1, 0,
		80,
		"open",
		now,
		now,
	)

	mock.ExpectQuery(`SELECT\s+id,\s*client_id,\s*company_id,\s*property_id,\s*title,\s*description,\s*location,\s*latitude,\s*longitude,\s*job_type,\s*listing_type,\s*COALESCE\(job_purpose,\s*''\),\s*requires_right_to_work,\s*vacancy_count,\s*\(\s*SELECT COUNT\(DISTINCT a\.id\)::integer\s+FROM applications a\s+WHERE a\.job_id = jobs\.id\s+AND \(\s*a\.status IN \('accepted', 'completed'\)\s+OR EXISTS \(\s*SELECT 1\s+FROM recruitment_hiring_outcomes h\s+WHERE h\.application_id = a\.id\s+AND h\.status = 'confirmed'\s*\)\s*\)\s*\),\s*budget,\s*status,\s*created_at,\s*updated_at\s+FROM jobs\s+WHERE id = \$1\s+LIMIT 1`).
		WithArgs(uint(12)).
		WillReturnRows(rows)

	job, err := repo.GetByID(context.Background(), 12)
	if err != nil {
		t.Fatalf("expected no error, got %v", err)
	}

	if job.ID != 12 {
		t.Fatalf("expected ID 12, got %d", job.ID)
	}

	if job.ClientID != 5 {
		t.Fatalf("expected client ID 5, got %d", job.ClientID)
	}

	if job.Title != "Cleaner needed" {
		t.Fatalf("unexpected title %q", job.Title)
	}

	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatalf("unmet expectations: %v", err)
	}
}

func TestSQLRepository_GetByID_NotFound(t *testing.T) {
	db, mock := newJobsSQLMock(t)
	repo := NewSQLRepository(db)

	mock.ExpectQuery(`SELECT\s+id,\s*client_id,\s*company_id,\s*property_id,\s*title,\s*description,\s*location,\s*latitude,\s*longitude,\s*job_type,\s*listing_type,\s*COALESCE\(job_purpose,\s*''\),\s*requires_right_to_work,\s*vacancy_count,\s*\(\s*SELECT COUNT\(DISTINCT a\.id\)::integer\s+FROM applications a\s+WHERE a\.job_id = jobs\.id\s+AND \(\s*a\.status IN \('accepted', 'completed'\)\s+OR EXISTS \(\s*SELECT 1\s+FROM recruitment_hiring_outcomes h\s+WHERE h\.application_id = a\.id\s+AND h\.status = 'confirmed'\s*\)\s*\)\s*\),\s*budget,\s*status,\s*created_at,\s*updated_at\s+FROM jobs\s+WHERE id = \$1\s+LIMIT 1`).
		WithArgs(uint(99)).
		WillReturnError(sql.ErrNoRows)

	job, err := repo.GetByID(context.Background(), 99)

	if job != nil {
		t.Fatalf("expected nil job, got %+v", job)
	}

	if !errors.Is(err, ErrJobNotFound) {
		t.Fatalf("expected ErrJobNotFound, got %v", err)
	}
}

func TestSQLRepository_GetByID_DatabaseError(t *testing.T) {
	db, mock := newJobsSQLMock(t)
	repo := NewSQLRepository(db)

	expected := errors.New("query failed")

	mock.ExpectQuery(`SELECT\s+id,\s*client_id,\s*company_id,\s*property_id,\s*title,\s*description,\s*location,\s*latitude,\s*longitude,\s*job_type,\s*listing_type,\s*COALESCE\(job_purpose,\s*''\),\s*requires_right_to_work,\s*vacancy_count,\s*\(\s*SELECT COUNT\(DISTINCT a\.id\)::integer\s+FROM applications a\s+WHERE a\.job_id = jobs\.id\s+AND \(\s*a\.status IN \('accepted', 'completed'\)\s+OR EXISTS \(\s*SELECT 1\s+FROM recruitment_hiring_outcomes h\s+WHERE h\.application_id = a\.id\s+AND h\.status = 'confirmed'\s*\)\s*\)\s*\),\s*budget,\s*status,\s*created_at,\s*updated_at\s+FROM jobs\s+WHERE id = \$1\s+LIMIT 1`).
		WithArgs(uint(12)).
		WillReturnError(expected)

	job, err := repo.GetByID(context.Background(), 12)

	if job != nil {
		t.Fatalf("expected nil job, got %+v", job)
	}

	if !errors.Is(err, expected) {
		t.Fatalf("expected %v, got %v", expected, err)
	}
}

func TestSQLRepository_GetByID_ScanError(t *testing.T) {
	db, mock := newJobsSQLMock(t)
	repo := NewSQLRepository(db)

	rows := sqlmock.NewRows([]string{
		"id",
		"client_id",
		"company_id",
		"property_id",
		"title",
		"description",
		"location",
		"latitude",
		"longitude",
		"job_type",
		"listing_type", "job_purpose", "requires_right_to_work", "vacancy_count", "filled_vacancies",
		"budget",
		"status",
		"created_at",
		"updated_at",
	}).AddRow(
		"not-an-integer",
		5,
		nil,
		nil,
		"Cleaner needed",
		"Clean a flat",
		"London",
		nil,
		nil,
		"domestic",
		"shift",
		"", false, 1, 0,
		80,
		"open",
		time.Now(),
		time.Now(),
	)

	mock.ExpectQuery(`SELECT\s+id,\s*client_id,\s*company_id,\s*property_id,\s*title,\s*description,\s*location,\s*latitude,\s*longitude,\s*job_type,\s*listing_type,\s*COALESCE\(job_purpose,\s*''\),\s*requires_right_to_work,\s*vacancy_count,\s*\(\s*SELECT COUNT\(DISTINCT a\.id\)::integer\s+FROM applications a\s+WHERE a\.job_id = jobs\.id\s+AND \(\s*a\.status IN \('accepted', 'completed'\)\s+OR EXISTS \(\s*SELECT 1\s+FROM recruitment_hiring_outcomes h\s+WHERE h\.application_id = a\.id\s+AND h\.status = 'confirmed'\s*\)\s*\)\s*\),\s*budget,\s*status,\s*created_at,\s*updated_at\s+FROM jobs\s+WHERE id = \$1\s+LIMIT 1`).
		WithArgs(uint(12)).
		WillReturnRows(rows)

	job, err := repo.GetByID(context.Background(), 12)

	if job != nil {
		t.Fatalf("expected nil job, got %+v", job)
	}

	if err == nil {
		t.Fatal("expected scan error")
	}
}

func TestSQLRepository_List_Success(t *testing.T) {
	db, mock := newJobsSQLMock(t)
	repo := NewSQLRepository(db)

	now := time.Now()

	rows := sqlmock.NewRows([]string{
		"id",
		"client_id",
		"company_id",
		"property_id",
		"title",
		"description",
		"location",
		"latitude",
		"longitude",
		"job_type",
		"listing_type", "job_purpose", "requires_right_to_work", "vacancy_count", "filled_vacancies",
		"budget",
		"status",
		"created_at",
		"updated_at",
	}).
		AddRow(
			1,
			5,
			nil,

			nil, "First job",
			"First description",
			"London",
			nil,
			nil,
			"domestic",
			"shift",
			"", false, 1, 0,
			50,
			"open",
			now,
			now,
		).
		AddRow(
			2,
			6,
			nil,

			nil, "Second job",
			"Second description",
			"Essex",
			nil,
			nil,
			"commercial",
			"job",
			"", false, 1, 0,
			100,
			"open",
			now,
			now,
		)

	mock.ExpectQuery("SELECT").
		WillReturnRows(rows)

	jobs, err := repo.List(context.Background(), Page{Limit: DefaultPageLimit})
	if err != nil {
		t.Fatalf("expected no error, got %v", err)
	}

	if len(jobs) != 2 {
		t.Fatalf("expected 2 jobs, got %d", len(jobs))
	}

	if jobs[0].ID != 1 {
		t.Fatalf("expected first ID 1, got %d", jobs[0].ID)
	}

	if jobs[1].ID != 2 {
		t.Fatalf("expected second ID 2, got %d", jobs[1].ID)
	}

	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatalf("unmet expectations: %v", err)
	}
}

func TestSQLRepository_List_OnlyOpenJobs(t *testing.T) {
	db, mock := newJobsSQLMock(t)
	repo := NewSQLRepository(db)

	now := time.Now()

	rows := sqlmock.NewRows([]string{
		"id",
		"client_id",
		"company_id",
		"property_id",
		"title",
		"description",
		"location",
		"latitude",
		"longitude",
		"job_type",
		"listing_type", "job_purpose", "requires_right_to_work", "vacancy_count", "filled_vacancies",
		"budget",
		"status",
		"created_at",
		"updated_at",
	}).AddRow(
		1,
		5,
		nil,

		nil, "Open job",
		"Available job",
		"London",
		nil,
		nil,
		"domestic",
		"shift",
		"", false, 1, 0,
		80,
		"open",
		now,
		now,
	)

	mock.ExpectQuery(
		`(?s)FROM jobs\s+WHERE status = 'open'\s+AND\s+\(\s+\(\s+jobs\.company_id IS NULL\s+AND EXISTS\s+\(\s+SELECT 1\s+FROM users job_owner\s+WHERE job_owner\.id = jobs\.client_id\s+AND job_owner\.account_status = 'active'\s+\)\s+\)\s+OR\s+\(\s+jobs\.company_id IS NOT NULL\s+AND EXISTS\s+\(\s+SELECT 1\s+FROM companies job_company\s+JOIN users company_owner\s+ON company_owner\.id = job_company\.owner_id\s+WHERE job_company\.id = jobs\.company_id\s+AND company_owner\.account_status = 'active'\s+\)\s+\)\s+\)\s+ORDER BY created_at DESC`,
	).WillReturnRows(rows)

	jobs, err := repo.List(context.Background(), Page{Limit: DefaultPageLimit})
	if err != nil {
		t.Fatalf("expected no error, got %v", err)
	}

	if len(jobs) != 1 {
		t.Fatalf("expected 1 open job, got %d", len(jobs))
	}

	if jobs[0].Status != "open" {
		t.Fatalf(
			"expected open status, got %q",
			jobs[0].Status,
		)
	}

	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatalf("unmet expectations: %v", err)
	}
}

func TestSQLRepository_List_QueryError(t *testing.T) {
	db, mock := newJobsSQLMock(t)
	repo := NewSQLRepository(db)

	expected := errors.New("query failed")

	mock.ExpectQuery("SELECT").
		WillReturnError(expected)

	jobs, err := repo.List(context.Background(), Page{Limit: DefaultPageLimit})

	if jobs != nil {
		t.Fatalf("expected nil jobs, got %+v", jobs)
	}

	if !errors.Is(err, expected) {
		t.Fatalf("expected %v, got %v", expected, err)
	}
}

func TestSQLRepository_List_ScanError(t *testing.T) {
	db, mock := newJobsSQLMock(t)
	repo := NewSQLRepository(db)

	rows := sqlmock.NewRows([]string{
		"id",
		"client_id",
		"company_id",
		"property_id",
		"title",
		"description",
		"location",
		"latitude",
		"longitude",
		"job_type",
		"listing_type", "job_purpose", "requires_right_to_work", "vacancy_count", "filled_vacancies",
		"budget",
		"status",
		"created_at",
		"updated_at",
	}).AddRow(
		"invalid-id",
		5,
		nil,

		nil, "Cleaner needed",
		"Clean flat",
		"London",
		nil,
		nil,
		"domestic",
		"shift",
		"", false, 1, 0,
		50,
		"open",
		time.Now(),
		time.Now(),
	)

	mock.ExpectQuery("SELECT").
		WillReturnRows(rows)

	jobs, err := repo.List(context.Background(), Page{Limit: DefaultPageLimit})

	if jobs != nil {
		t.Fatalf("expected nil jobs, got %+v", jobs)
	}

	if err == nil {
		t.Fatal("expected scan error")
	}
}

func TestSQLRepository_List_RowsError(t *testing.T) {
	db, mock := newJobsSQLMock(t)
	repo := NewSQLRepository(db)

	now := time.Now()

	rows := sqlmock.NewRows([]string{
		"id",
		"client_id",
		"company_id",
		"title",
		"description",
		"location",
		"latitude",
		"longitude",
		"job_type",
		"listing_type", "job_purpose", "requires_right_to_work", "vacancy_count", "filled_vacancies",
		"budget",
		"status",
		"created_at",
		"updated_at",
	}).
		AddRow(
			1,
			5,
			nil,
			"Cleaner needed",
			"Clean flat",
			"London",
			nil,
			nil,
			"domestic",
			"shift",
			"", false, 1, 0,
			50,
			"open",
			now,
			now,
		).
		RowError(0, errors.New("row iteration failed"))

	mock.ExpectQuery("SELECT").
		WillReturnRows(rows)

	jobs, err := repo.List(context.Background(), Page{Limit: DefaultPageLimit})

	if jobs != nil {
		t.Fatalf("expected nil jobs, got %+v", jobs)
	}

	if err == nil {
		t.Fatal("expected rows error")
	}
}

func TestSQLRepository_ListByClientID_Success(t *testing.T) {
	db, mock := newJobsSQLMock(t)
	repo := NewSQLRepository(db)

	now := time.Now()

	rows := sqlmock.NewRows([]string{
		"id",
		"client_id",
		"company_id",
		"property_id",
		"title",
		"description",
		"location",
		"latitude",
		"longitude",
		"job_type",
		"listing_type", "job_purpose", "requires_right_to_work", "vacancy_count", "filled_vacancies",
		"budget",
		"status",
		"created_at",
		"updated_at",
	}).AddRow(
		1,
		5,
		nil,

		10, "Cleaner needed",
		"Clean flat",
		"London",
		nil,
		nil,
		"domestic",
		"shift",
		"", false, 1, 0,
		50,
		"open",
		now,
		now,
	)

	mock.ExpectQuery("SELECT").
		WithArgs(uint(5)).
		WillReturnRows(rows)

	jobs, err := repo.ListByClientID(context.Background(), 5)
	if err != nil {
		t.Fatalf("expected no error, got %v", err)
	}

	if len(jobs) != 1 {
		t.Fatalf("expected 1 job, got %d", len(jobs))
	}

	if jobs[0].PropertyID == nil || *jobs[0].PropertyID != 10 {
		t.Fatalf("expected property ID 10, got %v", jobs[0].PropertyID)
	}
	if jobs[0].ClientID != 5 {
		t.Fatalf("expected client ID 5, got %d", jobs[0].ClientID)
	}
}

func TestSQLRepository_ListByClientID_QueryError(t *testing.T) {
	db, mock := newJobsSQLMock(t)
	repo := NewSQLRepository(db)

	expected := errors.New("query failed")

	mock.ExpectQuery("SELECT").
		WithArgs(uint(5)).
		WillReturnError(expected)

	jobs, err := repo.ListByClientID(context.Background(), 5)

	if jobs != nil {
		t.Fatalf("expected nil jobs, got %+v", jobs)
	}

	if !errors.Is(err, expected) {
		t.Fatalf("expected %v, got %v", expected, err)
	}
}

func TestSQLRepository_ListByClientID_ScanError(t *testing.T) {
	db, mock := newJobsSQLMock(t)
	repo := NewSQLRepository(db)

	rows := sqlmock.NewRows([]string{
		"id",
		"client_id",
		"company_id",
		"property_id",
		"title",
		"description",
		"location",
		"latitude",
		"longitude",
		"job_type",
		"listing_type", "job_purpose", "requires_right_to_work", "vacancy_count", "filled_vacancies",
		"budget",
		"status",
		"created_at",
		"updated_at",
	}).AddRow(
		"invalid-id",
		5,
		nil,

		nil, "Cleaner needed",
		"Clean flat",
		"London",
		nil,
		nil,
		"domestic",
		"shift",
		"", false, 1, 0,
		50,
		"open",
		time.Now(),
		time.Now(),
	)

	mock.ExpectQuery("SELECT").
		WithArgs(uint(5)).
		WillReturnRows(rows)

	jobs, err := repo.ListByClientID(context.Background(), 5)

	if jobs != nil {
		t.Fatalf("expected nil jobs, got %+v", jobs)
	}

	if err == nil {
		t.Fatal("expected scan error")
	}
}

func TestSQLRepository_ListByClientID_RowsError(t *testing.T) {
	db, mock := newJobsSQLMock(t)
	repo := NewSQLRepository(db)

	now := time.Now()

	rows := sqlmock.NewRows([]string{
		"id",
		"client_id",
		"company_id",
		"property_id",
		"title",
		"description",
		"location",
		"latitude",
		"longitude",
		"job_type",
		"listing_type", "job_purpose", "requires_right_to_work", "vacancy_count", "filled_vacancies",
		"budget",
		"status",
		"created_at",
		"updated_at",
	}).
		AddRow(
			1,
			5,
			nil,

			nil, "Cleaner needed",
			"Clean flat",
			"London",
			nil,
			nil,
			"domestic",
			"shift",
			"", false, 1, 0,
			50,
			"open",
			now,
			now,
		).
		RowError(0, errors.New("row iteration failed"))

	mock.ExpectQuery("SELECT").
		WithArgs(uint(5)).
		WillReturnRows(rows)

	jobs, err := repo.ListByClientID(context.Background(), 5)

	if jobs != nil {
		t.Fatalf("expected nil jobs, got %+v", jobs)
	}

	if err == nil {
		t.Fatal("expected rows error")
	}
}

func TestSQLRepository_Update_Success(t *testing.T) {
	db, mock := newJobsSQLMock(t)
	repo := NewSQLRepository(db)

	job := legacyMutationJob(12)
	original := job.UpdatedAt

	expectLegacyUpdateTransaction(mock, job, job)

	expectProtectedUpdate(mock, job, StatusOpen).
		WillReturnResult(sqlmock.NewResult(0, 1))

	mock.ExpectCommit()

	if err := repo.Update(legacyMutationContext(), job); err != nil {
		t.Fatalf("expected successful update, got %v", err)
	}

	if !job.UpdatedAt.After(original) {
		t.Fatal("successful update must advance version")
	}

	assertLegacyMutationExpectations(t, mock)
}

func TestSQLRepository_Update_ExecError(t *testing.T) {
	db, mock := newJobsSQLMock(t)
	repo := NewSQLRepository(db)

	job := legacyMutationJob(12)
	original := job.UpdatedAt
	expected := errors.New("update failed")

	expectLegacyUpdateTransaction(mock, job, job)

	expectProtectedUpdate(mock, job, StatusOpen).
		WillReturnError(expected)

	mock.ExpectRollback()

	err := repo.Update(legacyMutationContext(), job)

	if !errors.Is(err, expected) {
		t.Fatalf("expected %v, got %v", expected, err)
	}

	if !job.UpdatedAt.Equal(original) {
		t.Fatal("failed update changed version")
	}

	assertLegacyMutationExpectations(t, mock)
}

func TestSQLRepository_Update_RowsAffectedError(t *testing.T) {
	db, mock := newJobsSQLMock(t)
	repo := NewSQLRepository(db)

	job := legacyMutationJob(12)
	original := job.UpdatedAt
	expected := errors.New("rows affected failed")

	expectLegacyUpdateTransaction(mock, job, job)

	expectProtectedUpdate(mock, job, StatusOpen).
		WillReturnResult(sqlmock.NewErrorResult(expected))

	mock.ExpectRollback()

	err := repo.Update(legacyMutationContext(), job)

	if !errors.Is(err, expected) {
		t.Fatalf("expected %v, got %v", expected, err)
	}

	if !job.UpdatedAt.Equal(original) {
		t.Fatal("failed update changed version")
	}

	assertLegacyMutationExpectations(t, mock)
}

func TestSQLRepository_Update_NotFound(t *testing.T) {
	db, mock := newJobsSQLMock(t)
	repo := NewSQLRepository(db)

	job := legacyMutationJob(99)

	expectLegacyJobLookup(mock, job).
		WillReturnRows(sqlmock.NewRows([]string{"id"}))

	err := repo.Update(legacyMutationContext(), job)

	if !errors.Is(err, ErrJobNotFound) {
		t.Fatalf("expected ErrJobNotFound, got %v", err)
	}

	assertLegacyMutationExpectations(t, mock)
}

func TestSQLRepository_Delete_Success(t *testing.T) {
	db, mock := newJobsSQLMock(t)
	repo := NewSQLRepository(db)

	job := legacyMutationJob(12)

	mock.ExpectBegin()

	expectLegacyMutationLock(mock, job.ID).
		WillReturnRows(legacyMutationLockRows(job))

	expectLegacyActor(mock)

	mock.ExpectExec("DELETE FROM jobs").
		WithArgs(job.ID).
		WillReturnResult(sqlmock.NewResult(0, 1))

	mock.ExpectCommit()

	if err := repo.Delete(legacyMutationContext(), job.ID); err != nil {
		t.Fatalf("expected successful deletion, got %v", err)
	}

	assertLegacyMutationExpectations(t, mock)
}

func TestSQLRepository_Delete_ExecError(t *testing.T) {
	db, mock := newJobsSQLMock(t)
	repo := NewSQLRepository(db)

	job := legacyMutationJob(12)
	expected := errors.New("delete failed")

	mock.ExpectBegin()

	expectLegacyMutationLock(mock, job.ID).
		WillReturnRows(legacyMutationLockRows(job))

	expectLegacyActor(mock)

	mock.ExpectExec("DELETE FROM jobs").
		WithArgs(job.ID).
		WillReturnError(expected)

	mock.ExpectRollback()

	err := repo.Delete(legacyMutationContext(), job.ID)

	if !errors.Is(err, expected) {
		t.Fatalf("expected %v, got %v", expected, err)
	}

	assertLegacyMutationExpectations(t, mock)
}

func TestSQLRepository_Delete_RowsAffectedError(t *testing.T) {
	db, mock := newJobsSQLMock(t)
	repo := NewSQLRepository(db)

	job := legacyMutationJob(12)
	expected := errors.New("rows affected failed")

	mock.ExpectBegin()

	expectLegacyMutationLock(mock, job.ID).
		WillReturnRows(legacyMutationLockRows(job))

	expectLegacyActor(mock)

	mock.ExpectExec("DELETE FROM jobs").
		WithArgs(job.ID).
		WillReturnResult(sqlmock.NewErrorResult(expected))

	mock.ExpectRollback()

	err := repo.Delete(legacyMutationContext(), job.ID)

	if !errors.Is(err, expected) {
		t.Fatalf("expected %v, got %v", expected, err)
	}

	assertLegacyMutationExpectations(t, mock)
}

func TestSQLRepository_Delete_NotFound(t *testing.T) {
	db, mock := newJobsSQLMock(t)
	repo := NewSQLRepository(db)

	mock.ExpectBegin()

	expectLegacyMutationLock(mock, 99).
		WillReturnRows(sqlmock.NewRows([]string{"id"}))

	mock.ExpectRollback()

	err := repo.Delete(legacyMutationContext(), 99)

	if !errors.Is(err, ErrJobNotFound) {
		t.Fatalf("expected ErrJobNotFound, got %v", err)
	}

	assertLegacyMutationExpectations(t, mock)
}

func TestSQLRepository_Search_Success(t *testing.T) {
	db, mock := newJobsSQLMock(t)
	repo := NewSQLRepository(db)

	now := time.Now()

	rows := sqlmock.NewRows([]string{
		"id",
		"client_id",
		"company_id",
		"property_id",
		"title",
		"description",
		"location",
		"latitude",
		"longitude",
		"job_type",
		"listing_type", "job_purpose", "requires_right_to_work", "vacancy_count", "filled_vacancies",
		"budget",
		"status",
		"created_at",
		"updated_at",
	}).AddRow(
		1,
		5,
		nil,

		10, "Cleaner needed",
		"Clean flat",
		"London",
		nil,
		nil,
		"domestic",
		"shift",
		"", false, 1, 0,
		100,
		"open",
		now,
		now,
	)

	mock.ExpectQuery("SELECT").
		WithArgs(
			"%London%",
			"domestic",
			"shift",
			80,
		).
		WillReturnRows(rows)

	jobs, err := repo.Search(context.Background(), SearchJobRequest{
		Location:    "London",
		JobType:     "domestic",
		ListingType: "shift",
		MinBudget:   80,
	})
	if err != nil {
		t.Fatalf("expected no error, got %v", err)
	}

	if len(jobs) != 1 {
		t.Fatalf("expected 1 job, got %d", len(jobs))
	}

	if jobs[0].PropertyID == nil || *jobs[0].PropertyID != 10 {
		t.Fatalf("expected property ID 10, got %v", jobs[0].PropertyID)
	}
	if jobs[0].Budget != 100 {
		t.Fatalf("expected budget 100, got %d", jobs[0].Budget)
	}
}

func TestSQLRepository_Search_OnlyOpenJobs(t *testing.T) {
	db, mock := newJobsSQLMock(t)
	repo := NewSQLRepository(db)

	now := time.Now()

	rows := sqlmock.NewRows([]string{
		"id",
		"client_id",
		"company_id",
		"property_id",
		"title",
		"description",
		"location",
		"latitude",
		"longitude",
		"job_type",
		"listing_type", "job_purpose", "requires_right_to_work", "vacancy_count", "filled_vacancies",
		"budget",
		"status",
		"created_at",
		"updated_at",
	}).AddRow(
		1,
		5,
		nil,

		nil, "Cleaner needed",
		"Clean flat",
		"London",
		nil,
		nil,
		"domestic",
		"shift",
		"", false, 1, 0,
		100,
		"open",
		now,
		now,
	)

	mock.ExpectQuery(
		`(?s)FROM jobs\s+WHERE status = 'open'\s+AND\s+\(\s+\(\s+jobs\.company_id IS NULL\s+AND EXISTS\s+\(\s+SELECT 1\s+FROM users job_owner\s+WHERE job_owner\.id = jobs\.client_id\s+AND job_owner\.account_status = 'active'\s+\)\s+\)\s+OR\s+\(\s+jobs\.company_id IS NOT NULL\s+AND EXISTS\s+\(\s+SELECT 1\s+FROM companies job_company\s+JOIN users company_owner\s+ON company_owner\.id = job_company\.owner_id\s+WHERE job_company\.id = jobs\.company_id\s+AND company_owner\.account_status = 'active'\s+\)\s+\)\s+\)\s+AND LOWER\(location\) LIKE LOWER\(\$1\)`,
	).
		WithArgs("%London%").
		WillReturnRows(rows)

	jobs, err := repo.Search(
		context.Background(),
		SearchJobRequest{
			Location: "London",
		},
	)
	if err != nil {
		t.Fatalf("expected no error, got %v", err)
	}

	if len(jobs) != 1 {
		t.Fatalf("expected 1 open job, got %d", len(jobs))
	}

	if jobs[0].Status != "open" {
		t.Fatalf(
			"expected open status, got %q",
			jobs[0].Status,
		)
	}

	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatalf("unmet expectations: %v", err)
	}
}

func TestSQLRepository_Search_NoFilters(t *testing.T) {
	db, mock := newJobsSQLMock(t)
	repo := NewSQLRepository(db)

	mock.ExpectQuery("SELECT").
		WillReturnRows(sqlmock.NewRows([]string{
			"id",
			"client_id",
			"company_id",
			"property_id",
			"title",
			"description",
			"location",
			"latitude",
			"longitude",
			"job_type",
			"listing_type", "job_purpose", "requires_right_to_work", "vacancy_count", "filled_vacancies",
			"budget",
			"status",
			"created_at",
			"updated_at",
		}))

	jobs, err := repo.Search(context.Background(), SearchJobRequest{})
	if err != nil {
		t.Fatalf("expected no error, got %v", err)
	}

	if len(jobs) != 0 {
		t.Fatalf("expected no jobs, got %d", len(jobs))
	}
}

func TestSQLRepository_Search_QueryError(t *testing.T) {
	db, mock := newJobsSQLMock(t)
	repo := NewSQLRepository(db)

	expected := errors.New("search failed")

	mock.ExpectQuery("SELECT").
		WillReturnError(expected)

	jobs, err := repo.Search(context.Background(), SearchJobRequest{})

	if jobs != nil {
		t.Fatalf("expected nil jobs, got %+v", jobs)
	}

	if !errors.Is(err, expected) {
		t.Fatalf("expected %v, got %v", expected, err)
	}
}

func TestSQLRepository_Search_ScanError(t *testing.T) {
	db, mock := newJobsSQLMock(t)
	repo := NewSQLRepository(db)

	rows := sqlmock.NewRows([]string{
		"id",
		"client_id",
		"company_id",
		"property_id",
		"title",
		"description",
		"location",
		"latitude",
		"longitude",
		"job_type",
		"listing_type", "job_purpose", "requires_right_to_work", "vacancy_count", "filled_vacancies",
		"budget",
		"status",
		"created_at",
		"updated_at",
	}).AddRow(
		"invalid-id",
		5,
		nil,

		nil, "Cleaner needed",
		"Clean flat",
		"London",
		nil,
		nil,
		"domestic",
		"shift",
		"", false, 1, 0,
		100,
		"open",
		time.Now(),
		time.Now(),
	)

	mock.ExpectQuery("SELECT").
		WillReturnRows(rows)

	jobs, err := repo.Search(context.Background(), SearchJobRequest{})

	if jobs != nil {
		t.Fatalf("expected nil jobs, got %+v", jobs)
	}

	if err == nil {
		t.Fatal("expected scan error")
	}
}

func TestSQLRepository_Search_RowsError(t *testing.T) {
	db, mock := newJobsSQLMock(t)
	repo := NewSQLRepository(db)

	now := time.Now()

	rows := sqlmock.NewRows([]string{
		"id",
		"client_id",
		"company_id",
		"property_id",
		"title",
		"description",
		"location",
		"latitude",
		"longitude",
		"job_type",
		"listing_type", "job_purpose", "requires_right_to_work", "vacancy_count", "filled_vacancies",
		"budget",
		"status",
		"created_at",
		"updated_at",
	}).
		AddRow(
			1,
			5,
			nil,

			nil, "Cleaner needed",
			"Clean flat",
			"London",
			nil,
			nil,
			"domestic",
			"shift",
			"", false, 1, 0,
			100,
			"open",
			now,
			now,
		).
		RowError(0, errors.New("row iteration failed"))

	mock.ExpectQuery("SELECT").
		WillReturnRows(rows)

	jobs, err := repo.Search(context.Background(), SearchJobRequest{})

	if jobs != nil {
		t.Fatalf("expected nil jobs, got %+v", jobs)
	}

	if err == nil {
		t.Fatal("expected rows error")
	}
}

func TestSQLRepository_ListForAdmin_Success(t *testing.T) {
	db, mock := newJobsSQLMock(t)
	repo := NewSQLRepository(db)

	now := time.Now()

	filters := AdminJobFilters{
		Search:      "Cleaner",
		Status:      "paused",
		JobType:     "domestic",
		ListingType: "shift",
		ClientID:    5,
		Limit:       25,
		Offset:      10,
	}

	countPattern := `(?s)SELECT COUNT\(\*\).*FROM jobs.*WHERE 1 = 1.*LOWER\(title\) LIKE LOWER\(\$1\).*OR LOWER\(description\) LIKE LOWER\(\$1\).*OR LOWER\(location\) LIKE LOWER\(\$1\).*LOWER\(status\) = LOWER\(\$2\).*LOWER\(job_type\) = LOWER\(\$3\).*LOWER\(listing_type\) = LOWER\(\$4\).*client_id = \$5`

	mock.ExpectQuery(countPattern).
		WithArgs(
			"%Cleaner%",
			"paused",
			"domestic",
			"shift",
			uint(5),
		).
		WillReturnRows(
			sqlmock.NewRows([]string{"count"}).AddRow(1),
		)

	rows := sqlmock.NewRows([]string{
		"id",
		"client_id",
		"company_id",
		"property_id",
		"title",
		"description",
		"location",
		"latitude",
		"longitude",
		"job_type",
		"listing_type", "job_purpose", "requires_right_to_work", "vacancy_count", "filled_vacancies",
		"budget",
		"status",
		"created_at",
		"updated_at",
	}).AddRow(
		12,
		5,
		nil,

		10, "Cleaner needed",
		"Clean a flat",
		"London",
		nil,
		nil,
		"domestic",
		"shift",
		"", false, 1, 0,
		150,
		"paused",
		now,
		now,
	)

	listPattern := `(?s)SELECT.*FROM jobs.*WHERE 1 = 1.*LOWER\(title\) LIKE LOWER\(\$1\).*OR LOWER\(description\) LIKE LOWER\(\$1\).*OR LOWER\(location\) LIKE LOWER\(\$1\).*LOWER\(status\) = LOWER\(\$2\).*LOWER\(job_type\) = LOWER\(\$3\).*LOWER\(listing_type\) = LOWER\(\$4\).*client_id = \$5.*ORDER BY created_at DESC, id DESC.*LIMIT \$6.*OFFSET \$7`

	mock.ExpectQuery(listPattern).
		WithArgs(
			"%Cleaner%",
			"paused",
			"domestic",
			"shift",
			uint(5),
			25,
			10,
		).
		WillReturnRows(rows)

	jobs, total, err := repo.ListForAdmin(
		context.Background(),
		filters,
	)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	if len(jobs) != 1 || jobs[0].PropertyID == nil || *jobs[0].PropertyID != 10 {
		t.Fatalf("expected one job with property ID 10, got %+v", jobs)
	}
	if total != 1 {
		t.Fatalf("expected total 1, got %d", total)
	}

	if len(jobs) != 1 {
		t.Fatalf("expected 1 job, got %d", len(jobs))
	}

	if jobs[0].ID != 12 {
		t.Fatalf("expected job ID 12, got %d", jobs[0].ID)
	}

	if jobs[0].Status != "paused" {
		t.Fatalf("expected paused status, got %q", jobs[0].Status)
	}

	if jobs[0].JobType != "domestic" {
		t.Fatalf("expected domestic job type, got %q", jobs[0].JobType)
	}

	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatalf("unmet expectations: %v", err)
	}
}

func TestSQLRepository_ListForAdmin_JobTypeWithoutStatus(t *testing.T) {
	db, mock := newJobsSQLMock(t)
	repo := NewSQLRepository(db)

	mock.ExpectQuery(
		`(?s)SELECT COUNT\(\*\).*FROM jobs.*WHERE 1 = 1.*LOWER\(job_type\) = LOWER\(\$1\)`,
	).
		WithArgs("commercial").
		WillReturnRows(
			sqlmock.NewRows([]string{"count"}).AddRow(0),
		)

	mock.ExpectQuery(
		`(?s)SELECT.*FROM jobs.*WHERE 1 = 1.*LOWER\(job_type\) = LOWER\(\$1\).*ORDER BY created_at DESC, id DESC.*LIMIT \$2.*OFFSET \$3`,
	).
		WithArgs(
			"commercial",
			20,
			0,
		).
		WillReturnRows(
			sqlmock.NewRows([]string{
				"id",
				"client_id",
				"company_id",
				"property_id",
				"title",
				"description",
				"location",
				"latitude",
				"longitude",
				"job_type",
				"listing_type", "job_purpose", "requires_right_to_work", "vacancy_count", "filled_vacancies",
				"budget",
				"status",
				"created_at",
				"updated_at",
			}),
		)

	jobs, total, err := repo.ListForAdmin(
		context.Background(),
		AdminJobFilters{
			JobType: "commercial",
			Limit:   20,
		},
	)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	if total != 0 {
		t.Fatalf("expected total 0, got %d", total)
	}

	if jobs == nil {
		t.Fatal("expected empty jobs slice, got nil")
	}

	if len(jobs) != 0 {
		t.Fatalf("expected 0 jobs, got %d", len(jobs))
	}

	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatalf("unmet expectations: %v", err)
	}
}

func TestSQLRepository_ListForAdmin_NoFilters(t *testing.T) {
	db, mock := newJobsSQLMock(t)
	repo := NewSQLRepository(db)

	mock.ExpectQuery(
		`(?s)SELECT COUNT\(\*\).*FROM jobs.*WHERE 1 = 1`,
	).
		WillReturnRows(
			sqlmock.NewRows([]string{"count"}).AddRow(0),
		)

	mock.ExpectQuery(
		`(?s)SELECT.*FROM jobs.*WHERE 1 = 1.*ORDER BY created_at DESC, id DESC.*LIMIT \$1.*OFFSET \$2`,
	).
		WithArgs(20, 0).
		WillReturnRows(
			sqlmock.NewRows([]string{
				"id",
				"client_id",
				"company_id",
				"property_id",
				"title",
				"description",
				"location",
				"latitude",
				"longitude",
				"job_type",
				"listing_type", "job_purpose", "requires_right_to_work", "vacancy_count", "filled_vacancies",
				"budget",
				"status",
				"created_at",
				"updated_at",
			}),
		)

	jobs, total, err := repo.ListForAdmin(
		context.Background(),
		AdminJobFilters{
			Limit: 20,
		},
	)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	if total != 0 {
		t.Fatalf("expected total 0, got %d", total)
	}

	if jobs == nil {
		t.Fatal("expected empty jobs slice, got nil")
	}

	if len(jobs) != 0 {
		t.Fatalf("expected 0 jobs, got %d", len(jobs))
	}

	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatalf("unmet expectations: %v", err)
	}
}

func TestSQLRepository_ListForAdmin_CountError(t *testing.T) {
	db, mock := newJobsSQLMock(t)
	repo := NewSQLRepository(db)

	expectedErr := errors.New("count failed")

	mock.ExpectQuery(
		`(?s)SELECT COUNT\(\*\).*FROM jobs`,
	).
		WillReturnError(expectedErr)

	jobs, total, err := repo.ListForAdmin(
		context.Background(),
		AdminJobFilters{
			Limit: 20,
		},
	)

	if jobs != nil {
		t.Fatalf("expected nil jobs, got %+v", jobs)
	}

	if total != 0 {
		t.Fatalf("expected total 0, got %d", total)
	}

	if !errors.Is(err, expectedErr) {
		t.Fatalf("expected %v, got %v", expectedErr, err)
	}

	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatalf("unmet expectations: %v", err)
	}
}

func TestSQLRepository_ListForAdmin_QueryError(t *testing.T) {
	db, mock := newJobsSQLMock(t)
	repo := NewSQLRepository(db)

	expectedErr := errors.New("list failed")

	mock.ExpectQuery(
		`(?s)SELECT COUNT\(\*\).*FROM jobs`,
	).
		WillReturnRows(
			sqlmock.NewRows([]string{"count"}).AddRow(1),
		)

	mock.ExpectQuery(
		`(?s)SELECT.*FROM jobs`,
	).
		WithArgs(20, 0).
		WillReturnError(expectedErr)

	jobs, total, err := repo.ListForAdmin(
		context.Background(),
		AdminJobFilters{
			Limit: 20,
		},
	)

	if jobs != nil {
		t.Fatalf("expected nil jobs, got %+v", jobs)
	}

	if total != 0 {
		t.Fatalf("expected total 0 after query error, got %d", total)
	}

	if !errors.Is(err, expectedErr) {
		t.Fatalf("expected %v, got %v", expectedErr, err)
	}

	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatalf("unmet expectations: %v", err)
	}
}

func TestSQLRepository_Create_RepostedJob(t *testing.T) {
	db, mock := newJobsSQLMock(t)
	repo := NewSQLRepository(db)

	originalJobID := uint(42)

	job := &Job{
		ClientID:          5,
		Title:             "Cleaner needed again",
		Description:       "Clean a flat",
		Location:          "London",
		JobType:           "domestic",
		JobPurpose:        "personal_cleaning",
		ListingType:       "shift",
		Budget:            80,
		RepostedFromJobID: &originalJobID,
	}

	mock.ExpectBegin()
	expectCreationIdentity(mock, job.ClientID, "household")
	mock.ExpectQuery("INSERT INTO jobs").
		WithArgs(
			job.ClientID,
			job.CompanyID,
			job.PropertyID,
			job.Title,
			job.Description,
			job.Location,
			job.Latitude,
			job.Longitude,
			job.JobType,
			job.ListingType,
			job.Budget,
			"open",
			sqlmock.AnyArg(),
			sqlmock.AnyArg(),
			originalJobID,
			job.IdempotencyKey,
			job.IdempotencyRequestHash,
			job.JobPurpose, 1,
			false,
		).
		WillReturnRows(
			sqlmock.NewRows([]string{"id"}).AddRow(99),
		)

	mock.ExpectCommit()

	err := repo.Create(context.Background(), job)
	if err != nil {
		t.Fatalf("create reposted job: %v", err)
	}

	if job.ID != 99 {
		t.Fatalf("expected new job ID 99, got %d", job.ID)
	}

	if job.RepostedFromJobID == nil ||
		*job.RepostedFromJobID != originalJobID {
		t.Fatalf("expected repost source %d", originalJobID)
	}

	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatal(err)
	}
}
