package jobs

import (
	"context"
	"database/sql"
	"errors"
	"testing"
	"time"

	"github.com/DATA-DOG/go-sqlmock"
)

func TestSQLRepository_GetByIdempotencyKey_WithProperty(t *testing.T) {
	db, mock := newJobsSQLMock(t)
	repo := NewSQLRepository(db)

	now := time.Now()
	key := "property-job-request"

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
		"reposted_from_job_id",
		"idempotency_request_hash",
	}).AddRow(
		42, 5, nil, 10,
		"Cleaner needed", "Clean a flat", "London",
		nil, nil, "domestic", "shift", "", true, 1, 0, 100,
		"open", now, now, nil, "request-hash",
	)

	mock.ExpectQuery(`(?s)SELECT.*company_id,\s*property_id,.*FROM jobs`).
		WithArgs(uint(5), key).
		WillReturnRows(rows)

	job, err := repo.GetByIdempotencyKey(
		context.Background(), 5, key,
	)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if job == nil {
		t.Fatal("expected job")
	}
	if !job.RequiresRightToWork {
		t.Fatal("expected Right to Work requirement")
	}
	if job.PropertyID == nil || *job.PropertyID != 10 {
		t.Fatalf("expected property ID 10, got %v", job.PropertyID)
	}
	if job.IdempotencyKey == nil || *job.IdempotencyKey != key {
		t.Fatalf("expected idempotency key %q", key)
	}
	if job.IdempotencyRequestHash == nil || *job.IdempotencyRequestHash != "request-hash" {
		t.Fatalf("unexpected request hash: %v", job.IdempotencyRequestHash)
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatalf("unmet expectations: %v", err)
	}
}

func TestSQLRepository_GetByIdempotencyKey_NullProperty(t *testing.T) {
	db, mock := newJobsSQLMock(t)
	repo := NewSQLRepository(db)

	now := time.Now()
	key := "legacy-job-request"

	rows := sqlmock.NewRows([]string{
		"id", "client_id", "company_id", "property_id",
		"title", "description", "location",
		"latitude", "longitude", "job_type",
		"listing_type", "job_purpose", "requires_right_to_work", "vacancy_count", "filled_vacancies", "budget", "status",
		"created_at", "updated_at",
		"reposted_from_job_id", "idempotency_request_hash",
	}).AddRow(
		43, 5, nil, nil,
		"Legacy job", "Clean a flat", "London",
		nil, nil, "domestic", "shift", "", false, 1, 0, 80,
		"open", now, now, nil, "legacy-hash",
	)

	mock.ExpectQuery(`(?s)SELECT.*property_id.*FROM jobs`).
		WithArgs(uint(5), key).
		WillReturnRows(rows)

	job, err := repo.GetByIdempotencyKey(
		context.Background(), 5, key,
	)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if job != nil && job.RequiresRightToWork {
		t.Fatal("legacy job must remain optional")
	}
	if job == nil || job.PropertyID != nil {
		t.Fatalf("expected job with nil property ID, got %+v", job)
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatalf("unmet expectations: %v", err)
	}
}

func TestSQLRepository_GetByIdempotencyKey_NotFound(t *testing.T) {
	db, mock := newJobsSQLMock(t)
	repo := NewSQLRepository(db)

	mock.ExpectQuery(`(?s)SELECT.*FROM jobs`).
		WithArgs(uint(5), "missing-key").
		WillReturnError(sql.ErrNoRows)

	job, err := repo.GetByIdempotencyKey(
		context.Background(), 5, "missing-key",
	)
	if job != nil || !errors.Is(err, ErrJobNotFound) {
		t.Fatalf("expected ErrJobNotFound, got job=%+v err=%v", job, err)
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatalf("unmet expectations: %v", err)
	}
}

func TestSQLRepository_GetByIdempotencyKey_QueryError(t *testing.T) {
	db, mock := newJobsSQLMock(t)
	repo := NewSQLRepository(db)

	expected := errors.New("database unavailable")

	mock.ExpectQuery(`(?s)SELECT.*FROM jobs`).
		WithArgs(uint(5), "failed-key").
		WillReturnError(expected)

	job, err := repo.GetByIdempotencyKey(
		context.Background(), 5, "failed-key",
	)
	if job != nil || !errors.Is(err, expected) {
		t.Fatalf("expected database error, got job=%+v err=%v", job, err)
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatalf("unmet expectations: %v", err)
	}
}
