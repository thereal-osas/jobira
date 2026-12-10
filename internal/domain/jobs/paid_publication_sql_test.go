package jobs

import (
	"context"
	"database/sql"
	"errors"
	"testing"
	"time"

	"github.com/DATA-DOG/go-sqlmock"
)

func newPaidPublicationTest(
	t *testing.T,
) (*SQLRepository, sqlmock.Sqlmock) {
	t.Helper()

	db, mock, err := sqlmock.New()
	if err != nil {
		t.Fatal(err)
	}

	t.Cleanup(func() {
		if err := mock.ExpectationsWereMet(); err != nil {
			t.Error(err)
		}
		db.Close()
	})

	return NewSQLRepository(db), mock
}

func expectPaidPublicationJob(
	mock sqlmock.Sqlmock,
	status string,
) {
	now := time.Now()

	mock.ExpectQuery(`SELECT[\s\S]*FROM jobs[\s\S]*FOR UPDATE`).
		WithArgs(uint(42)).
		WillReturnRows(
			sqlmock.NewRows([]string{
				"id", "client_id", "company_id",
				"property_id", "title", "description",
				"location", "latitude", "longitude",
				"job_type", "listing_type", "budget",
				"status", "created_at", "updated_at",
			}).AddRow(
				42, 7, nil, nil,
				"Cleaner needed", "Domestic cleaning",
				"London", nil, nil,
				"domestic", "shift", 1500,
				status, now, now,
			),
		)
}

func expectPaidPublicationEvidence(
	mock sqlmock.Sqlmock,
	paid bool,
) {
	rows := sqlmock.NewRows([]string{"id"})

	if paid {
		rows.AddRow(10)
	}

	mock.ExpectQuery(
		`SELECT id FROM job_posting_payments[\s\S]*FOR SHARE`,
	).
		WithArgs(uint(42), uint(7), "domestic").
		WillReturnRows(rows)
}

func expectPaidPublicationUpdate(
	mock sqlmock.Sqlmock,
) {
	mock.ExpectExec(`UPDATE jobs[\s\S]*pending_payment`).
		WithArgs(uint(42), sqlmock.AnyArg()).
		WillReturnResult(sqlmock.NewResult(0, 1))
}

func expectPaidPublicationDaily(
	mock sqlmock.Sqlmock,
) {
	mock.ExpectExec(`INSERT INTO user_daily_access`).
		WithArgs(uint(7), sqlmock.AnyArg()).
		WillReturnResult(sqlmock.NewResult(0, 1))
}

func expectPaidPublicationUsage(
	mock sqlmock.Sqlmock,
) {
	mock.ExpectExec(`INSERT INTO user_usage`).
		WithArgs(uint(7), sqlmock.AnyArg()).
		WillReturnResult(sqlmock.NewResult(0, 1))
}

func TestPaidPublicationInputProtection(t *testing.T) {
	repo, _ := newPaidPublicationTest(t)

	t.Run("zero_job_id", func(t *testing.T) {
		_, err := repo.PublishPaidJobAtomic(
			context.Background(), 0, true, true,
		)

		if !errors.Is(err, ErrInvalidInput) {
			t.Fatalf("unexpected error: %v", err)
		}
	})

	t.Run("nil_context", func(t *testing.T) {
		_, err := repo.PublishPaidJobAtomic(
			nil, 42, true, true,
		)

		if !errors.Is(err, ErrInvalidInput) {
			t.Fatalf("unexpected error: %v", err)
		}
	})

	t.Run("cancelled_context", func(t *testing.T) {
		ctx, cancel := context.WithCancel(
			context.Background(),
		)
		cancel()

		_, err := repo.PublishPaidJobAtomic(
			ctx, 42, true, true,
		)

		if !errors.Is(err, context.Canceled) {
			t.Fatalf("unexpected error: %v", err)
		}
	})
}

func TestPaidPublicationEvidenceProtection(t *testing.T) {
	for _, status := range []string{
		StatusPendingPayment,
		StatusOpen,
	} {
		t.Run(status+"_without_payment", func(t *testing.T) {
			repo, mock := newPaidPublicationTest(t)

			mock.ExpectBegin()
			expectPaidPublicationJob(mock, status)
			expectPaidPublicationEvidence(mock, false)
			mock.ExpectRollback()

			job, err := repo.PublishPaidJobAtomic(
				context.Background(), 42, true, true,
			)

			if job != nil ||
				!errors.Is(err, ErrPaidPublicationRequired) {
				t.Fatalf("job=%+v error=%v", job, err)
			}
		})
	}

	t.Run("missing_job", func(t *testing.T) {
		repo, mock := newPaidPublicationTest(t)

		mock.ExpectBegin()
		mock.ExpectQuery(`SELECT[\s\S]*FROM jobs`).
			WithArgs(uint(42)).
			WillReturnError(sql.ErrNoRows)
		mock.ExpectRollback()

		_, err := repo.PublishPaidJobAtomic(
			context.Background(), 42, true, true,
		)

		if !errors.Is(err, ErrJobNotFound) {
			t.Fatalf("unexpected error: %v", err)
		}
	})
}

func TestPaidPublicationStateProtection(t *testing.T) {
	for _, status := range []string{
		StatusPaused,
		StatusClosed,
		"unknown",
	} {
		t.Run(status, func(t *testing.T) {
			repo, mock := newPaidPublicationTest(t)

			mock.ExpectBegin()
			expectPaidPublicationJob(mock, status)
			mock.ExpectRollback()

			_, err := repo.PublishPaidJobAtomic(
				context.Background(), 42, true, true,
			)

			if !errors.Is(err, ErrInvalidStatusTransition) {
				t.Fatalf("unexpected error: %v", err)
			}
		})
	}

	t.Run("paid_replay_without_counter_updates", func(t *testing.T) {
		repo, mock := newPaidPublicationTest(t)

		mock.ExpectBegin()
		expectPaidPublicationJob(mock, StatusOpen)
		expectPaidPublicationEvidence(mock, true)
		mock.ExpectCommit()

		job, err := repo.PublishPaidJobAtomic(
			context.Background(), 42, true, true,
		)

		if err != nil || job == nil ||
			job.Status != StatusOpen {
			t.Fatalf("job=%+v error=%v", job, err)
		}
	})
}

func TestPaidPublicationTransactionProtection(t *testing.T) {
	t.Run("publication_and_both_counters", func(t *testing.T) {
		repo, mock := newPaidPublicationTest(t)

		mock.ExpectBegin()
		expectPaidPublicationJob(mock, StatusPendingPayment)
		expectPaidPublicationEvidence(mock, true)
		expectPaidPublicationPurposeAuthorization(mock)
		expectPaidPublicationUpdate(mock)
		expectPaidPublicationUsage(mock)
		expectPaidPublicationDaily(mock)
		mock.ExpectCommit()

		job, err := repo.PublishPaidJobAtomic(
			context.Background(), 42, true, true,
		)

		if err != nil || job == nil ||
			job.Status != StatusOpen {
			t.Fatalf("job=%+v error=%v", job, err)
		}
	})

	t.Run("daily_counter_failure", func(t *testing.T) {
		repo, mock := newPaidPublicationTest(t)
		expected := errors.New("daily counter failure")

		mock.ExpectBegin()
		expectPaidPublicationJob(mock, StatusPendingPayment)
		expectPaidPublicationEvidence(mock, true)
		expectPaidPublicationPurposeAuthorization(mock)
		expectPaidPublicationUpdate(mock)
		expectPaidPublicationUsage(mock)

		mock.ExpectExec(`INSERT INTO user_daily_access`).
			WithArgs(uint(7), sqlmock.AnyArg()).
			WillReturnError(expected)

		mock.ExpectRollback()

		job, err := repo.PublishPaidJobAtomic(
			context.Background(), 42, true, true,
		)

		if job != nil || !errors.Is(err, expected) {
			t.Fatalf("job=%+v error=%v", job, err)
		}
	})

	t.Run("total_counter_failure", func(t *testing.T) {
		repo, mock := newPaidPublicationTest(t)
		expected := errors.New("total counter failure")

		mock.ExpectBegin()
		expectPaidPublicationJob(mock, StatusPendingPayment)
		expectPaidPublicationEvidence(mock, true)
		expectPaidPublicationPurposeAuthorization(mock)
		expectPaidPublicationUpdate(mock)

		mock.ExpectExec(`INSERT INTO user_usage`).
			WithArgs(uint(7), sqlmock.AnyArg()).
			WillReturnError(expected)

		mock.ExpectRollback()

		job, err := repo.PublishPaidJobAtomic(
			context.Background(), 42, true, true,
		)

		if job != nil || !errors.Is(err, expected) {
			t.Fatalf("job=%+v error=%v", job, err)
		}
	})

	t.Run("commit_failure", func(t *testing.T) {
		repo, mock := newPaidPublicationTest(t)
		expected := errors.New("commit failed")

		mock.ExpectBegin()
		expectPaidPublicationJob(mock, StatusPendingPayment)
		expectPaidPublicationEvidence(mock, true)
		expectPaidPublicationPurposeAuthorization(mock)
		expectPaidPublicationUpdate(mock)
		expectPaidPublicationUsage(mock)
		expectPaidPublicationDaily(mock)
		mock.ExpectCommit().WillReturnError(expected)

		job, err := repo.PublishPaidJobAtomic(
			context.Background(), 42, true, true,
		)

		if job != nil || !errors.Is(err, expected) {
			t.Fatalf("job=%+v error=%v", job, err)
		}
	})
}

func expectPaidPublicationPurposeAuthorization(mock sqlmock.Sqlmock) {
	mock.ExpectQuery(`SELECT COALESCE\(job_purpose`).
		WithArgs(uint(42)).
		WillReturnRows(
			sqlmock.NewRows([]string{"job_purpose"}).
				AddRow("personal_cleaning"),
		)

	mock.ExpectQuery(`SELECT role,[\s\S]*account_family[\s\S]*FOR SHARE`).
		WithArgs(uint(7)).
		WillReturnRows(
			sqlmock.NewRows([]string{
				"role", "account_family", "account_status",
			}).AddRow("client", "household", "active"),
		)
}

func TestPaidPublicationPurposeRejections(t *testing.T) {
	t.Run("unclassified_job", func(t *testing.T) {
		repo, mock := newPaidPublicationTest(t)

		mock.ExpectBegin()
		expectPaidPublicationJob(mock, StatusPendingPayment)
		expectPaidPublicationEvidence(mock, true)

		mock.ExpectQuery(`SELECT COALESCE\(job_purpose`).
			WithArgs(uint(42)).
			WillReturnRows(
				sqlmock.NewRows([]string{"job_purpose"}).
					AddRow(""),
			)

		mock.ExpectRollback()

		job, err := repo.PublishPaidJobAtomic(
			context.Background(), 42, true, true,
		)

		if job != nil || !errors.Is(err, ErrForbidden) {
			t.Fatalf("job=%+v error=%v", job, err)
		}
	})

	t.Run("household_recruitment", func(t *testing.T) {
		repo, mock := newPaidPublicationTest(t)

		mock.ExpectBegin()
		expectPaidPublicationJob(mock, StatusPendingPayment)
		expectPaidPublicationEvidence(mock, true)

		mock.ExpectQuery(`SELECT COALESCE\(job_purpose`).
			WithArgs(uint(42)).
			WillReturnRows(
				sqlmock.NewRows([]string{"job_purpose"}).
					AddRow("recruitment"),
			)

		mock.ExpectQuery(`SELECT role,[\s\S]*account_family[\s\S]*FOR SHARE`).
			WithArgs(uint(7)).
			WillReturnRows(
				sqlmock.NewRows([]string{
					"role", "account_family", "account_status",
				}).AddRow("client", "household", "active"),
			)

		mock.ExpectRollback()

		job, err := repo.PublishPaidJobAtomic(
			context.Background(), 42, true, true,
		)

		if job != nil || !errors.Is(err, ErrForbidden) {
			t.Fatalf("job=%+v error=%v", job, err)
		}
	})

	t.Run("suspended_publisher", func(t *testing.T) {
		repo, mock := newPaidPublicationTest(t)

		mock.ExpectBegin()
		expectPaidPublicationJob(mock, StatusPendingPayment)
		expectPaidPublicationEvidence(mock, true)

		mock.ExpectQuery(`SELECT COALESCE\(job_purpose`).
			WithArgs(uint(42)).
			WillReturnRows(
				sqlmock.NewRows([]string{"job_purpose"}).
					AddRow("personal_cleaning"),
			)

		mock.ExpectQuery(`SELECT role,[\s\S]*account_family[\s\S]*FOR SHARE`).
			WithArgs(uint(7)).
			WillReturnRows(
				sqlmock.NewRows([]string{
					"role", "account_family", "account_status",
				}).AddRow("client", "household", "suspended"),
			)

		mock.ExpectRollback()

		job, err := repo.PublishPaidJobAtomic(
			context.Background(), 42, true, true,
		)

		if job != nil || !errors.Is(err, ErrForbidden) {
			t.Fatalf("job=%+v error=%v", job, err)
		}
	})

	t.Run("identity_query_failure", func(t *testing.T) {
		repo, mock := newPaidPublicationTest(t)
		expected := errors.New("identity lookup failed")

		mock.ExpectBegin()
		expectPaidPublicationJob(mock, StatusPendingPayment)
		expectPaidPublicationEvidence(mock, true)

		mock.ExpectQuery(`SELECT COALESCE\(job_purpose`).
			WithArgs(uint(42)).
			WillReturnRows(
				sqlmock.NewRows([]string{"job_purpose"}).
					AddRow("personal_cleaning"),
			)

		mock.ExpectQuery(`SELECT role,[\s\S]*account_family[\s\S]*FOR SHARE`).
			WithArgs(uint(7)).
			WillReturnError(expected)

		mock.ExpectRollback()

		job, err := repo.PublishPaidJobAtomic(
			context.Background(), 42, true, true,
		)

		if job != nil || !errors.Is(err, expected) {
			t.Fatalf("job=%+v error=%v", job, err)
		}
	})
}
