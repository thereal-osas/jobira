package jobs

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/DATA-DOG/go-sqlmock"
	"github.com/lib/pq"
)

func transactionTestJob() *Job {
	key := "transaction-test-001"
	hash := "original-request-fingerprint"

	return &Job{
		ClientID:               5,
		Title:                  "Office cleaner",
		Description:            "Weekly office cleaning",
		Location:               "London",
		JobType:                "commercial",
		JobPurpose:             "commercial_cleaning",
		ListingType:            "shift",
		Budget:                 100,
		IdempotencyKey:         &key,
		IdempotencyRequestHash: &hash,
	}
}

func expectCreationIdentity(
	mock sqlmock.Sqlmock,
	clientID uint,
	family string,
) {
	mock.ExpectQuery(
		`SELECT role,[\s\S]*account_family[\s\S]*account_status[\s\S]*FROM users[\s\S]*WHERE id = \$1[\s\S]*FOR SHARE`,
	).
		WithArgs(clientID).
		WillReturnRows(
			sqlmock.NewRows([]string{
				"role", "account_family", "account_status",
			}).AddRow("client", family, "active"),
		)
}

func expectTransactionJobInsert(
	mock sqlmock.Sqlmock,
	jobID int64,
) {
	mock.ExpectQuery(`INSERT INTO jobs`).
		WithArgs(
			uint(5),
			nil,
			nil,
			"Office cleaner",
			"Weekly office cleaning",
			"London",
			nil,
			nil,
			"commercial",
			"shift",
			100,
			StatusOpen,
			sqlmock.AnyArg(),
			sqlmock.AnyArg(),
			nil,
			"transaction-test-001",
			"original-request-fingerprint",
			"commercial_cleaning", 1,
			false,
		).
		WillReturnRows(
			sqlmock.NewRows([]string{"id"}).AddRow(jobID),
		)
}

func expectLifetimePostingAccess(mock sqlmock.Sqlmock) {
	mock.ExpectExec(`INSERT INTO user_usage`).
		WithArgs(uint(5), sqlmock.AnyArg()).
		WillReturnResult(sqlmock.NewResult(0, 1))

	mock.ExpectQuery(`SELECT user_id FROM user_usage WHERE user_id = \$1 FOR UPDATE`).
		WithArgs(uint(5)).
		WillReturnRows(
			sqlmock.NewRows([]string{"user_id"}).AddRow(5),
		)

	mock.ExpectExec(`INSERT INTO user_daily_access`).
		WithArgs(uint(5), sqlmock.AnyArg()).
		WillReturnResult(sqlmock.NewResult(0, 1))

	mock.ExpectQuery(`SELECT user_id FROM user_daily_access WHERE user_id = \$1 AND access_date = CURRENT_DATE FOR UPDATE`).
		WithArgs(uint(5)).
		WillReturnRows(
			sqlmock.NewRows([]string{"user_id"}).AddRow(5),
		)

	mock.ExpectQuery(`SELECT plan_id FROM user_subscriptions WHERE user_id = \$1 FOR SHARE`).
		WithArgs(uint(5)).
		WillReturnRows(sqlmock.NewRows([]string{"plan_id"}))

	mock.ExpectExec(`INSERT INTO user_usage`).
		WithArgs(uint(5), sqlmock.AnyArg()).
		WillReturnResult(sqlmock.NewResult(0, 0))

	mock.ExpectExec(`INSERT INTO user_daily_access`).
		WithArgs(uint(5), sqlmock.AnyArg()).
		WillReturnResult(sqlmock.NewResult(0, 0))

	mock.ExpectQuery(`SELECT[\s\S]*uu.user_id`).
		WithArgs(uint(5)).
		WillReturnRows(
			sqlmock.NewRows([]string{
				"user_id",
				"subscription_status",
				"paid_access_eligible",
				"paid_job_post_limit",
				"job_post_count",
				"free_job_post_limit",
				"free_job_posts_used",
				"jobs_posted_today",
				"daily_job_post_limit",
			}).AddRow(5, "none", false, 0, 0, 2, 0, 0, 5),
		)

	mock.ExpectQuery(`SELECT`).
		WillReturnRows(
			sqlmock.NewRows([]string{
				"role",
				"account_family",
				"account_status",
				"launch_grace_enabled",
				"launch_grace_started_at",
				"now",
				"standard_available",
				"paid",
			}).AddRow(
				"client",
				"business_client",
				"active",
				false,
				nil,
				time.Date(2026, 12, 4, 12, 0, 0, 0, time.UTC),
				true,
				false,
			),
		)
}

func TestCreateWithPostingUsageCommit(t *testing.T) {
	db, mock := newJobsSQLMock(t)
	repo := NewSQLRepository(db)
	job := transactionTestJob()

	mock.ExpectBegin()
	expectCreationIdentity(mock, job.ClientID, "business_client")
	expectLifetimePostingAccess(mock)
	expectTransactionJobInsert(mock, 101)

	mock.ExpectExec(`INSERT INTO user_usage`).
		WillReturnResult(sqlmock.NewResult(0, 1))

	mock.ExpectExec(`UPDATE user_usage`).
		WithArgs(uint(5), sqlmock.AnyArg(), true).
		WillReturnResult(sqlmock.NewResult(0, 1))

	mock.ExpectExec(`INSERT INTO user_daily_access`).
		WillReturnResult(sqlmock.NewResult(0, 1))

	mock.ExpectExec(`UPDATE user_daily_access`).
		WillReturnResult(sqlmock.NewResult(0, 1))

	mock.ExpectCommit()

	err := repo.CreateWithPostingUsage(
		context.Background(),
		job,
		true,
		true,
	)
	if err != nil {
		t.Fatalf("expected successful transaction, got %v", err)
	}

	if job.ID != 101 {
		t.Fatalf("expected job ID 101, got %d", job.ID)
	}

	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatal(err)
	}
}

func TestCreateWithPostingUsageInsertFailureRollsBack(t *testing.T) {
	db, mock := newJobsSQLMock(t)
	repo := NewSQLRepository(db)
	job := transactionTestJob()

	mock.ExpectBegin()
	expectCreationIdentity(mock, job.ClientID, "business_client")
	expectLifetimePostingAccess(mock)

	expected := errors.New("job insert failed")
	mock.ExpectQuery(`INSERT INTO jobs`).
		WillReturnError(expected)

	mock.ExpectRollback()

	err := repo.CreateWithPostingUsage(
		context.Background(),
		job,
		true,
		true,
	)

	if !errors.Is(err, expected) {
		t.Fatalf("expected insert failure, got %v", err)
	}

	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatal(err)
	}
}

func TestCreateWithPostingUsageCounterFailureRollsBack(t *testing.T) {
	db, mock := newJobsSQLMock(t)
	repo := NewSQLRepository(db)
	job := transactionTestJob()

	mock.ExpectBegin()
	expectCreationIdentity(mock, job.ClientID, "business_client")
	expectLifetimePostingAccess(mock)
	expected := errors.New("daily counter failed")
	expectTransactionJobInsert(mock, 102)

	mock.ExpectExec(`INSERT INTO user_usage`).
		WillReturnResult(sqlmock.NewResult(0, 1))

	mock.ExpectExec(`UPDATE user_usage`).
		WithArgs(uint(5), sqlmock.AnyArg(), true).
		WillReturnResult(sqlmock.NewResult(0, 1))

	mock.ExpectExec(`INSERT INTO user_daily_access`).
		WillReturnResult(sqlmock.NewResult(0, 1))

	mock.ExpectExec(`UPDATE user_daily_access`).
		WillReturnError(expected)

	mock.ExpectRollback()

	err := repo.CreateWithPostingUsage(
		context.Background(),
		job,
		true,
		true,
	)

	if !errors.Is(err, expected) {
		t.Fatalf("expected daily counter failure, got %v", err)
	}

	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatal(err)
	}
}

func TestCreateWithPostingUsageDuplicateKeyRollsBack(t *testing.T) {
	db, mock := newJobsSQLMock(t)
	repo := NewSQLRepository(db)
	job := transactionTestJob()

	mock.ExpectBegin()
	expectCreationIdentity(mock, job.ClientID, "business_client")
	expectLifetimePostingAccess(mock)

	mock.ExpectQuery(`INSERT INTO jobs`).
		WillReturnError(&pq.Error{
			Code:       "23505",
			Constraint: "idx_jobs_client_idempotency",
		})

	mock.ExpectRollback()

	err := repo.CreateWithPostingUsage(
		context.Background(),
		job,
		true,
		true,
	)

	var pqErr *pq.Error
	if !errors.As(err, &pqErr) {
		t.Fatalf("expected PostgreSQL error, got %v", err)
	}

	if string(pqErr.Code) != "23505" {
		t.Fatalf("expected 23505, got %s", pqErr.Code)
	}

	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatal(err)
	}
}
