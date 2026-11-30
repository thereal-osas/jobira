package bookings

import (
	"context"
	"database/sql"
	"errors"
	"testing"

	"github.com/DATA-DOG/go-sqlmock"
)

func expectCompletionJobLock(
	mock sqlmock.Sqlmock,
	status string,
) {
	mock.ExpectQuery(`SELECT status FROM jobs WHERE id = \$1 FOR UPDATE`).
		WithArgs(uint(7)).
		WillReturnRows(
			sqlmock.NewRows([]string{"status"}).AddRow(status),
		)
}

func expectCompletionBookingUpdate(
	mock sqlmock.Sqlmock,
) *sqlmock.ExpectedExec {
	return mock.ExpectExec(
		`UPDATE bookings SET status = 'completed'.*AND job_id = \$3.*AND cleaner_id = \$4.*AND status IN`,
	).WithArgs(
		sqlmock.AnyArg(),
		uint(1),
		uint(7),
		uint(8),
	)
}

func expectCompletionJobUpdate(
	mock sqlmock.Sqlmock,
	status string,
) *sqlmock.ExpectedExec {
	return mock.ExpectExec(
		`UPDATE jobs SET status = 'completed'.*WHERE id = \$2.*AND status = \$3`,
	).WithArgs(
		sqlmock.AnyArg(),
		uint(7),
		status,
	)
}

func TestAtomicCompletionLegitimate(t *testing.T) {
	for _, status := range []string{
		"open",
		"paused",
		"closed",
		"completed",
	} {
		t.Run(status, func(t *testing.T) {
			repo, mock, _ := newRepositoryMock(t)

			mock.ExpectBegin()

			expectCompletionJobLock(mock, status)

			expectCompletionBookingUpdate(mock).
				WillReturnResult(sqlmock.NewResult(0, 1))

			if status != "completed" {
				expectCompletionJobUpdate(mock, status).
					WillReturnResult(sqlmock.NewResult(0, 1))
			}

			mock.ExpectCommit()

			err := repo.CompleteWithJobTransaction(
				context.Background(), 1, 7, 8,
			)

			if err != nil {
				t.Fatal(err)
			}

			if err := mock.ExpectationsWereMet(); err != nil {
				t.Fatal(err)
			}
		})
	}
}

func TestAtomicCompletionUnpaidProtection(t *testing.T) {
	for _, status := range []string{
		"pending_payment",
		"draft",
		"cancelled",
		"unknown",
	} {
		t.Run(status, func(t *testing.T) {
			repo, mock, _ := newRepositoryMock(t)

			mock.ExpectBegin()

			expectCompletionJobLock(mock, status)

			mock.ExpectRollback()

			err := repo.CompleteWithJobTransaction(
				context.Background(), 1, 7, 8,
			)

			if !errors.Is(err, ErrBookingConflict) {
				t.Fatalf("expected conflict, got %v", err)
			}

			if err := mock.ExpectationsWereMet(); err != nil {
				t.Fatal(err)
			}
		})
	}
}

func TestAtomicCompletionBookingConflict(t *testing.T) {
	t.Run("conditional_update_rejected", func(t *testing.T) {
		repo, mock, _ := newRepositoryMock(t)

		mock.ExpectBegin()

		expectCompletionJobLock(mock, "open")

		expectCompletionBookingUpdate(mock).
			WillReturnResult(sqlmock.NewResult(0, 0))

		mock.ExpectRollback()

		err := repo.CompleteWithJobTransaction(
			context.Background(), 1, 7, 8,
		)

		if !errors.Is(err, ErrBookingConflict) {
			t.Fatalf("expected conflict, got %v", err)
		}

		if err := mock.ExpectationsWereMet(); err != nil {
			t.Fatal(err)
		}
	})

	t.Run("missing_job", func(t *testing.T) {
		repo, mock, _ := newRepositoryMock(t)

		mock.ExpectBegin()

		mock.ExpectQuery(`SELECT status FROM jobs WHERE id = \$1 FOR UPDATE`).
			WithArgs(uint(7)).
			WillReturnError(sql.ErrNoRows)

		mock.ExpectRollback()

		err := repo.CompleteWithJobTransaction(
			context.Background(), 1, 7, 8,
		)

		if !errors.Is(err, ErrBookingConflict) {
			t.Fatalf("expected conflict, got %v", err)
		}

		if err := mock.ExpectationsWereMet(); err != nil {
			t.Fatal(err)
		}
	})

	t.Run("invalid_identity", func(t *testing.T) {
		repo, mock, _ := newRepositoryMock(t)

		err := repo.CompleteWithJobTransaction(
			context.Background(), 1, 7, 0,
		)

		if !errors.Is(err, ErrInvalidInput) {
			t.Fatalf("expected invalid input, got %v", err)
		}

		if err := mock.ExpectationsWereMet(); err != nil {
			t.Fatal(err)
		}
	})
}

func TestAtomicCompletionRollback(t *testing.T) {
	failure := errors.New("database failure")

	for _, stage := range []string{
		"begin",
		"job_lock",
		"booking_update",
		"job_update",
		"commit",
	} {
		t.Run(stage, func(t *testing.T) {
			repo, mock, _ := newRepositoryMock(t)

			if stage == "begin" {
				mock.ExpectBegin().WillReturnError(failure)
			} else {
				mock.ExpectBegin()

				if stage == "job_lock" {
					mock.ExpectQuery(`SELECT status FROM jobs WHERE id = \$1 FOR UPDATE`).
						WithArgs(uint(7)).
						WillReturnError(failure)

					mock.ExpectRollback()
				} else {
					expectCompletionJobLock(mock, "open")

					if stage == "booking_update" {
						expectCompletionBookingUpdate(mock).
							WillReturnError(failure)

						mock.ExpectRollback()
					} else {
						expectCompletionBookingUpdate(mock).
							WillReturnResult(sqlmock.NewResult(0, 1))

						if stage == "job_update" {
							expectCompletionJobUpdate(mock, "open").
								WillReturnError(failure)

							mock.ExpectRollback()
						} else {
							expectCompletionJobUpdate(mock, "open").
								WillReturnResult(sqlmock.NewResult(0, 1))

							mock.ExpectCommit().WillReturnError(failure)
						}
					}
				}
			}

			err := repo.CompleteWithJobTransaction(
				context.Background(), 1, 7, 8,
			)

			if !errors.Is(err, failure) {
				t.Fatalf("expected %v, got %v", failure, err)
			}

			if err := mock.ExpectationsWereMet(); err != nil {
				t.Fatal(err)
			}
		})
	}
}
