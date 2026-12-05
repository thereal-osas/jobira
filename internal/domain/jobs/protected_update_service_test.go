package jobs

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/DATA-DOG/go-sqlmock"
)

type protectedServiceRepository struct {
	Repository

	calls           int
	job             *Job
	expectedStatus  string
	expectedVersion time.Time
	err             error
}

func (r *protectedServiceRepository) UpdateProtected(
	ctx context.Context,
	job *Job,
	expectedStatus string,
	expectedUpdatedAt time.Time,
) error {
	r.calls++
	r.job = job
	r.expectedStatus = expectedStatus
	r.expectedVersion = expectedUpdatedAt

	return r.err
}

type unprotectedServiceRepository struct {
	Repository
}

func TestProtectedServiceDelegation(t *testing.T) {
	tests := []struct {
		name string
		from string
		to   string
	}{
		{
			"ordinary_edit",
			StatusOpen,
			StatusOpen,
		},
		{
			"pause",
			StatusOpen,
			StatusPaused,
		},
		{
			"reopen",
			StatusPaused,
			StatusOpen,
		},
		{
			"close",
			StatusOpen,
			StatusClosed,
		},
		{
			"pending_payment_edit",
			StatusPendingPayment,
			StatusPendingPayment,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			repo := &protectedServiceRepository{}
			service := NewService(repo, nil, nil)

			job := protectedUpdateFixture()
			version := job.UpdatedAt
			job.Status = tt.to

			err := service.updateJobProtected(
				context.Background(),
				job,
				tt.from,
				version,
			)

			if err != nil ||
				repo.calls != 1 ||
				repo.job != job ||
				repo.expectedStatus != tt.from ||
				!repo.expectedVersion.Equal(version) {
				t.Fatalf(
					"error=%v repository=%+v",
					err, repo,
				)
			}
		})
	}
}

func TestProtectedServiceFailClosed(t *testing.T) {
	t.Run("missing_protected_repository", func(t *testing.T) {
		repo := &unprotectedServiceRepository{}
		service := NewService(repo, nil, nil)

		job := protectedUpdateFixture()

		err := service.updateJobProtected(
			context.Background(),
			job,
			job.Status,
			job.UpdatedAt,
		)

		if !errors.Is(
			err, ErrProtectedJobUpdateUnavailable,
		) {
			t.Fatalf("unexpected error: %v", err)
		}
	})
}

func TestProtectedServiceErrorPropagation(t *testing.T) {
	tests := []struct {
		name     string
		expected error
	}{
		{
			"concurrent_update",
			ErrConcurrentJobUpdate,
		},
		{
			"invalid_transition",
			ErrInvalidStatusTransition,
		},
		{
			"missing_job",
			ErrJobNotFound,
		},
		{
			"invalid_input",
			ErrInvalidInput,
		},
		{
			"database_failure",
			errors.New("database unavailable"),
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			repo := &protectedServiceRepository{
				err: tt.expected,
			}

			service := NewService(repo, nil, nil)
			job := protectedUpdateFixture()

			err := service.updateJobProtected(
				context.Background(),
				job,
				job.Status,
				job.UpdatedAt,
			)

			if !errors.Is(err, tt.expected) ||
				repo.calls != 1 {
				t.Fatalf(
					"error=%v calls=%d",
					err, repo.calls,
				)
			}
		})
	}
}

func TestProtectedUpdateVersionIntegrity(t *testing.T) {
	t.Run("successful_update_advances_version", func(t *testing.T) {
		repo, mock := newPaidPublicationTest(t)

		job := protectedUpdateFixture()
		original := job.UpdatedAt

		expectProtectedUpdate(mock, job, StatusOpen).
			WillReturnResult(
				sqlmock.NewResult(0, 1),
			)

		err := executeProtectedUpdate(context.Background(), repo.db,
			job,
			StatusOpen,
			original,
		)

		if err != nil ||
			!job.UpdatedAt.After(original) {
			t.Fatalf(
				"error=%v original=%v updated=%v",
				err, original, job.UpdatedAt,
			)
		}
	})

	t.Run("future_version_remains_monotonic", func(t *testing.T) {
		repo, mock := newPaidPublicationTest(t)

		job := protectedUpdateFixture()
		job.UpdatedAt = time.Now().UTC().
			Add(time.Hour).
			Truncate(time.Microsecond)

		original := job.UpdatedAt

		expectProtectedUpdate(mock, job, StatusOpen).
			WillReturnResult(
				sqlmock.NewResult(0, 1),
			)

		err := executeProtectedUpdate(context.Background(), repo.db,
			job,
			StatusOpen,
			original,
		)

		expected := original.Add(time.Microsecond)

		if err != nil ||
			!job.UpdatedAt.Equal(expected) {
			t.Fatalf(
				"error=%v expected=%v actual=%v",
				err, expected, job.UpdatedAt,
			)
		}
	})

	t.Run("conflict_preserves_original_version", func(t *testing.T) {
		repo, mock := newPaidPublicationTest(t)

		job := protectedUpdateFixture()
		original := job.UpdatedAt

		expectProtectedUpdate(mock, job, StatusOpen).
			WillReturnResult(
				sqlmock.NewResult(0, 0),
			)

		err := executeProtectedUpdate(context.Background(), repo.db,
			job,
			StatusOpen,
			original,
		)

		if !errors.Is(err, ErrConcurrentJobUpdate) ||
			!job.UpdatedAt.Equal(original) {
			t.Fatalf(
				"error=%v original=%v actual=%v",
				err, original, job.UpdatedAt,
			)
		}
	})

	t.Run("database_failure_preserves_version", func(t *testing.T) {
		repo, mock := newPaidPublicationTest(t)

		job := protectedUpdateFixture()
		original := job.UpdatedAt
		expected := errors.New("update failed")

		expectProtectedUpdate(mock, job, StatusOpen).
			WillReturnError(expected)

		err := executeProtectedUpdate(context.Background(), repo.db,
			job,
			StatusOpen,
			original,
		)

		if !errors.Is(err, expected) ||
			!job.UpdatedAt.Equal(original) {
			t.Fatalf(
				"error=%v original=%v actual=%v",
				err, original, job.UpdatedAt,
			)
		}
	})
}
