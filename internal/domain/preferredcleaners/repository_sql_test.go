package preferredcleaners

import (
	"context"
	"errors"
	"regexp"
	"testing"
	"time"

	"github.com/DATA-DOG/go-sqlmock"
)

func TestNewSQLRepository(t *testing.T) {
	db, _, err := sqlmock.New()
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()

	repo := NewSQLRepository(db)

	if repo == nil {
		t.Fatal("expected repository")
	}

	if repo.db != db {
		t.Fatal("expected database assigned")
	}
}

func TestSQLRepository_Create_Success(t *testing.T) {
	db, mock, err := sqlmock.New()
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()

	repo := NewSQLRepository(db)
	now := time.Now()

	mock.ExpectQuery(
		regexp.QuoteMeta(`
			INSERT INTO preferred_cleaners (
				client_id,
				cleaner_id
			)
			VALUES ($1, $2)
			RETURNING id, created_at
		`),
	).
		WithArgs(
			uint(5),
			uint(8),
		).
		WillReturnRows(
			sqlmock.NewRows([]string{
				"id",
				"created_at",
			}).AddRow(
				12,
				now,
			),
		)

	preferred := &PreferredCleaners{
		ClientID:  5,
		CleanerID: 8,
	}

	err = repo.Create(
		context.Background(),
		preferred,
	)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	if preferred.ID != 12 {
		t.Fatalf(
			"expected ID 12, got %d",
			preferred.ID,
		)
	}

	if preferred.CreatedAt.IsZero() {
		t.Fatal("expected created_at")
	}

	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatalf("unmet SQL expectations: %v", err)
	}
}

func TestSQLRepository_Create_DatabaseError(t *testing.T) {
	db, mock, err := sqlmock.New()
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()

	repo := NewSQLRepository(db)
	expectedErr := errors.New("create failed")

	mock.ExpectQuery(
		regexp.QuoteMeta(
			"INSERT INTO preferred_cleaners",
		),
	).
		WillReturnError(expectedErr)

	err = repo.Create(
		context.Background(),
		&PreferredCleaners{},
	)

	if !errors.Is(err, expectedErr) {
		t.Fatalf(
			"expected %v, got %v",
			expectedErr,
			err,
		)
	}

	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatalf("unmet SQL expectations: %v", err)
	}
}

func TestSQLRepository_Exists_True(t *testing.T) {
	db, mock, err := sqlmock.New()
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()

	repo := NewSQLRepository(db)

	mock.ExpectQuery(
		regexp.QuoteMeta(`
			SELECT EXISTS (
				SELECT 1
				FROM preferred_cleaners
				WHERE client_id = $1
				AND cleaner_id = $2
			)
		`),
	).
		WithArgs(
			uint(5),
			uint(8),
		).
		WillReturnRows(
			sqlmock.NewRows([]string{"exists"}).
				AddRow(true),
		)

	exists, err := repo.Exists(
		context.Background(),
		5,
		8,
	)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	if !exists {
		t.Fatal("expected exists to be true")
	}

	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatalf("unmet SQL expectations: %v", err)
	}
}

func TestSQLRepository_Exists_False(t *testing.T) {
	db, mock, err := sqlmock.New()
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()

	repo := NewSQLRepository(db)

	mock.ExpectQuery(
		regexp.QuoteMeta(
			"SELECT EXISTS",
		),
	).
		WithArgs(
			uint(5),
			uint(8),
		).
		WillReturnRows(
			sqlmock.NewRows([]string{"exists"}).
				AddRow(false),
		)

	exists, err := repo.Exists(
		context.Background(),
		5,
		8,
	)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	if exists {
		t.Fatal("expected exists to be false")
	}

	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatalf("unmet SQL expectations: %v", err)
	}
}

func TestSQLRepository_Exists_DatabaseError(t *testing.T) {
	db, mock, err := sqlmock.New()
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()

	repo := NewSQLRepository(db)
	expectedErr := errors.New("exists check failed")

	mock.ExpectQuery(
		regexp.QuoteMeta(
			"SELECT EXISTS",
		),
	).
		WithArgs(
			uint(5),
			uint(8),
		).
		WillReturnError(expectedErr)

	exists, err := repo.Exists(
		context.Background(),
		5,
		8,
	)

	if exists {
		t.Fatal("expected exists to be false")
	}

	if !errors.Is(err, expectedErr) {
		t.Fatalf(
			"expected %v, got %v",
			expectedErr,
			err,
		)
	}

	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatalf("unmet SQL expectations: %v", err)
	}
}

func TestSQLRepository_Delete_Success(t *testing.T) {
	db, mock, err := sqlmock.New()
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()

	repo := NewSQLRepository(db)

	mock.ExpectExec(
		regexp.QuoteMeta(`
			DELETE FROM preferred_cleaners
			WHERE client_id = $1
			AND cleaner_id = $2
		`),
	).
		WithArgs(
			uint(5),
			uint(8),
		).
		WillReturnResult(
			sqlmock.NewResult(0, 1),
		)

	err = repo.Delete(
		context.Background(),
		5,
		8,
	)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatalf("unmet SQL expectations: %v", err)
	}
}

func TestSQLRepository_Delete_NotFound(t *testing.T) {
	db, mock, err := sqlmock.New()
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()

	repo := NewSQLRepository(db)

	mock.ExpectExec(
		regexp.QuoteMeta(`
			DELETE FROM preferred_cleaners
			WHERE client_id = $1
			AND cleaner_id = $2
		`),
	).
		WithArgs(
			uint(5),
			uint(999),
		).
		WillReturnResult(
			sqlmock.NewResult(0, 0),
		)

	err = repo.Delete(
		context.Background(),
		5,
		999,
	)

	if !errors.Is(err, ErrPreferredCleanerNotFound) {
		t.Fatalf(
			"expected ErrPreferredCleanerNotFound, got %v",
			err,
		)
	}

	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatalf("unmet SQL expectations: %v", err)
	}
}

func TestSQLRepository_Delete_DatabaseError(t *testing.T) {
	db, mock, err := sqlmock.New()
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()

	repo := NewSQLRepository(db)
	expectedErr := errors.New("delete failed")

	mock.ExpectExec(
		regexp.QuoteMeta(
			"DELETE FROM preferred_cleaners",
		),
	).
		WithArgs(
			uint(5),
			uint(8),
		).
		WillReturnError(expectedErr)

	err = repo.Delete(
		context.Background(),
		5,
		8,
	)

	if !errors.Is(err, expectedErr) {
		t.Fatalf(
			"expected %v, got %v",
			expectedErr,
			err,
		)
	}

	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatalf("unmet SQL expectations: %v", err)
	}
}

func TestSQLRepository_ListByClientID_Success(t *testing.T) {
	db, mock, err := sqlmock.New()
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()

	repo := NewSQLRepository(db)
	now := time.Now()

	rows := sqlmock.NewRows([]string{
		"id",
		"cleaner_id",
		"full_name",
		"city",
		"region",
		"availability_status",
		"years_experience",
		"services_offered",
		"jobs_completed",
		"reliability_score",
		"badge",
		"is_verified",
		"created_at",
	}).
		AddRow(
			1,
			8,
			"Jane Smith",
			"London",
			"Greater London",
			"available_immediately",
			4,
			"domestic,end_of_tenancy",
			27,
			94,
			"trusted",
			true,
			now,
		).
		AddRow(
			2,
			9,
			"Alex Brown",
			"London",
			"Greater London",
			"weekends_only",
			2,
			"domestic",
			11,
			88,
			"reliable",
			false,
			now.Add(-time.Hour),
		)

	mock.ExpectQuery(
		regexp.QuoteMeta(`
			SELECT
				pc.id,
				pc.cleaner_id,
				u.full_name,
				COALESCE(cp.city, ''),
				COALESCE(cp.region, ''),
				COALESCE(cp.availability_status, ''),
				COALESCE(cp.years_experience, 0),
				COALESCE(cp.services_offered, ''),
				COALESCE(cp.jobs_completed, 0),
				COALESCE(cp.reliability_score, 0),
				COALESCE(cp.badge, ''),
				COALESCE(cp.is_verified, false),
				pc.created_at
			FROM preferred_cleaners pc
			INNER JOIN users u
				ON u.id = pc.cleaner_id
			LEFT JOIN cleaner_profiles cp
				ON cp.user_id = pc.cleaner_id
			WHERE pc.client_id = $1
			ORDER BY pc.created_at DESC
		`),
	).
		WithArgs(uint(5)).
		WillReturnRows(rows)

	cleaners, err := repo.ListByClientID(
		context.Background(),
		5,
	)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	if len(cleaners) != 2 {
		t.Fatalf(
			"expected 2 cleaners, got %d",
			len(cleaners),
		)
	}

	first := cleaners[0]

	if first.ID != 1 {
		t.Fatalf(
			"expected first ID 1, got %d",
			first.ID,
		)
	}

	if first.CleanerID != 8 {
		t.Fatalf(
			"expected cleaner ID 8, got %d",
			first.CleanerID,
		)
	}

	if first.FullName != "Jane Smith" {
		t.Fatalf(
			"expected Jane Smith, got %q",
			first.FullName,
		)
	}

	if first.City != "London" {
		t.Fatalf(
			"expected London, got %q",
			first.City,
		)
	}

	if first.Region != "Greater London" {
		t.Fatalf(
			"expected Greater London, got %q",
			first.Region,
		)
	}

	if first.AvailabilityStatus != "available_immediately" {
		t.Fatalf(
			"unexpected availability status: %q",
			first.AvailabilityStatus,
		)
	}

	if first.YearsExperience != 4 {
		t.Fatalf(
			"expected 4 years experience, got %d",
			first.YearsExperience,
		)
	}

	if first.ServicesOffered != "domestic,end_of_tenancy" {
		t.Fatalf(
			"unexpected services offered: %q",
			first.ServicesOffered,
		)
	}

	if first.JobsCompleted != 27 {
		t.Fatalf(
			"expected 27 jobs completed, got %d",
			first.JobsCompleted,
		)
	}

	if first.ReliabilityScore != 94 {
		t.Fatalf(
			"expected reliability score 94, got %d",
			first.ReliabilityScore,
		)
	}

	if first.Badge != "trusted" {
		t.Fatalf(
			"expected trusted badge, got %q",
			first.Badge,
		)
	}

	if !first.IsVerified {
		t.Fatal("expected first cleaner to be verified")
	}

	if !first.PreferredSince.Equal(now) {
		t.Fatalf(
			"expected preferred_since %v, got %v",
			now,
			first.PreferredSince,
		)
	}

	if cleaners[1].CleanerID != 9 {
		t.Fatalf(
			"expected second cleaner ID 9, got %d",
			cleaners[1].CleanerID,
		)
	}

	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatalf("unmet SQL expectations: %v", err)
	}
}

func TestSQLRepository_ListByClientID_MissingProfile(t *testing.T) {
	db, mock, err := sqlmock.New()
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()

	repo := NewSQLRepository(db)
	now := time.Now()

	rows := sqlmock.NewRows([]string{
		"id",
		"cleaner_id",
		"full_name",
		"city",
		"region",
		"availability_status",
		"years_experience",
		"services_offered",
		"jobs_completed",
		"reliability_score",
		"badge",
		"is_verified",
		"created_at",
	}).AddRow(
		1,
		8,
		"Jane Smith",
		"",
		"",
		"",
		0,
		"",
		0,
		0,
		"",
		false,
		now,
	)

	mock.ExpectQuery(
		regexp.QuoteMeta(
			"FROM preferred_cleaners pc",
		),
	).
		WithArgs(uint(5)).
		WillReturnRows(rows)

	cleaners, err := repo.ListByClientID(
		context.Background(),
		5,
	)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	if len(cleaners) != 1 {
		t.Fatalf(
			"expected 1 cleaner, got %d",
			len(cleaners),
		)
	}

	cleaner := cleaners[0]

	if cleaner.FullName != "Jane Smith" {
		t.Fatalf(
			"expected Jane Smith, got %q",
			cleaner.FullName,
		)
	}

	if cleaner.City != "" {
		t.Fatalf(
			"expected empty city, got %q",
			cleaner.City,
		)
	}

	if cleaner.YearsExperience != 0 {
		t.Fatalf(
			"expected zero years experience, got %d",
			cleaner.YearsExperience,
		)
	}

	if cleaner.IsVerified {
		t.Fatal("expected cleaner to be unverified")
	}

	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatalf("unmet SQL expectations: %v", err)
	}
}

func TestSQLRepository_ListByClientID_Empty(t *testing.T) {
	db, mock, err := sqlmock.New()
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()

	repo := NewSQLRepository(db)

	mock.ExpectQuery(
		regexp.QuoteMeta(
			"FROM preferred_cleaners pc",
		),
	).
		WithArgs(uint(5)).
		WillReturnRows(
			sqlmock.NewRows([]string{
				"id",
				"cleaner_id",
				"full_name",
				"city",
				"region",
				"availability_status",
				"years_experience",
				"services_offered",
				"jobs_completed",
				"reliability_score",
				"badge",
				"is_verified",
				"created_at",
			}),
		)

	cleaners, err := repo.ListByClientID(
		context.Background(),
		5,
	)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	if len(cleaners) != 0 {
		t.Fatalf(
			"expected no cleaners, got %d",
			len(cleaners),
		)
	}

	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatalf("unmet SQL expectations: %v", err)
	}
}

func TestSQLRepository_ListByClientID_QueryError(t *testing.T) {
	db, mock, err := sqlmock.New()
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()

	repo := NewSQLRepository(db)
	expectedErr := errors.New("query failed")

	mock.ExpectQuery(
		regexp.QuoteMeta(
			"FROM preferred_cleaners pc",
		),
	).
		WithArgs(uint(5)).
		WillReturnError(expectedErr)

	cleaners, err := repo.ListByClientID(
		context.Background(),
		5,
	)

	if cleaners != nil {
		t.Fatalf(
			"expected nil cleaners, got %+v",
			cleaners,
		)
	}

	if !errors.Is(err, expectedErr) {
		t.Fatalf(
			"expected %v, got %v",
			expectedErr,
			err,
		)
	}

	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatalf("unmet SQL expectations: %v", err)
	}
}

func TestSQLRepository_ListByClientID_ScanError(t *testing.T) {
	db, mock, err := sqlmock.New()
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()

	repo := NewSQLRepository(db)
	now := time.Now()

	rows := sqlmock.NewRows([]string{
		"id",
		"cleaner_id",
		"full_name",
		"city",
		"region",
		"availability_status",
		"years_experience",
		"services_offered",
		"jobs_completed",
		"reliability_score",
		"badge",
		"is_verified",
		"created_at",
	}).AddRow(
		"invalid-id",
		8,
		"Jane Smith",
		"London",
		"Greater London",
		"available_immediately",
		4,
		"domestic",
		27,
		94,
		"trusted",
		true,
		now,
	)

	mock.ExpectQuery(
		regexp.QuoteMeta(
			"FROM preferred_cleaners pc",
		),
	).
		WithArgs(uint(5)).
		WillReturnRows(rows)

	cleaners, err := repo.ListByClientID(
		context.Background(),
		5,
	)

	if cleaners != nil {
		t.Fatalf(
			"expected nil cleaners, got %+v",
			cleaners,
		)
	}

	if err == nil {
		t.Fatal("expected scan error")
	}

	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatalf("unmet SQL expectations: %v", err)
	}
}

func TestSQLRepository_ListByClientID_RowsError(t *testing.T) {
	db, mock, err := sqlmock.New()
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()

	repo := NewSQLRepository(db)
	now := time.Now()
	expectedErr := errors.New("rows failed")

	rows := sqlmock.NewRows([]string{
		"id",
		"cleaner_id",
		"full_name",
		"city",
		"region",
		"availability_status",
		"years_experience",
		"services_offered",
		"jobs_completed",
		"reliability_score",
		"badge",
		"is_verified",
		"created_at",
	}).
		AddRow(
			1,
			8,
			"Jane Smith",
			"London",
			"Greater London",
			"available_immediately",
			4,
			"domestic",
			27,
			94,
			"trusted",
			true,
			now,
		).
		RowError(0, expectedErr)

	mock.ExpectQuery(
		regexp.QuoteMeta(
			"FROM preferred_cleaners pc",
		),
	).
		WithArgs(uint(5)).
		WillReturnRows(rows)

	cleaners, err := repo.ListByClientID(
		context.Background(),
		5,
	)

	if cleaners != nil {
		t.Fatalf(
			"expected nil cleaners, got %+v",
			cleaners,
		)
	}

	if !errors.Is(err, expectedErr) {
		t.Fatalf(
			"expected %v, got %v",
			expectedErr,
			err,
		)
	}

	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatalf("unmet SQL expectations: %v", err)
	}
}
