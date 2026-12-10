package jobs

import (
	"context"
	"errors"
	"testing"
)

type atomicPublicationServiceRepo struct {
	Repository

	calls  int
	jobID  uint
	daily  bool
	usage  bool
	result *Job
	err    error
}

func (r *atomicPublicationServiceRepo) PublishPaidJobAtomic(
	ctx context.Context,
	jobID uint,
	countDaily bool,
	countUsage bool,
) (*Job, error) {
	r.calls++
	r.jobID = jobID
	r.daily = countDaily
	r.usage = countUsage

	return r.result, r.err
}

type unavailablePublicationRepo struct {
	Repository
}

func TestAtomicPublicationServiceInput(t *testing.T) {
	tests := []struct {
		name     string
		ctx      context.Context
		id       uint
		expected error
	}{
		{
			"zero_id",
			context.Background(),
			0,
			ErrInvalidInput,
		},
		{
			"nil_context",
			nil,
			42,
			ErrInvalidInput,
		},
	}

	ctx, cancel := context.WithCancel(
		context.Background(),
	)
	cancel()

	tests = append(tests, struct {
		name     string
		ctx      context.Context
		id       uint
		expected error
	}{
		"cancelled_context",
		ctx,
		42,
		context.Canceled,
	})

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			repo := &atomicPublicationServiceRepo{}
			service := NewService(repo, nil, nil)

			job, err := service.PublishPaidJob(
				tt.ctx, tt.id,
			)

			if job != nil ||
				!errors.Is(err, tt.expected) ||
				repo.calls != 0 {
				t.Fatalf(
					"job=%+v error=%v calls=%d",
					job, err, repo.calls,
				)
			}
		})
	}
}

func TestAtomicPublicationServiceDelegation(t *testing.T) {
	t.Run("delegates_once", func(t *testing.T) {
		repo := &atomicPublicationServiceRepo{
			result: &Job{
				ID:     42,
				Status: StatusOpen,
			},
		}

		service := NewService(repo, nil, nil)

		job, err := service.PublishPaidJob(
			context.Background(), 42,
		)

		if err != nil || job == nil ||
			job.ID != 42 ||
			repo.calls != 1 ||
			repo.jobID != 42 ||
			repo.daily || repo.usage {
			t.Fatalf(
				"job=%+v error=%v repo=%+v",
				job, err, repo,
			)
		}
	})

	t.Run("missing_atomic_repository_fails_closed", func(t *testing.T) {
		repo := &unavailablePublicationRepo{}
		service := NewService(repo, nil, nil)

		job, err := service.PublishPaidJob(
			context.Background(), 42,
		)

		if job != nil ||
			!errors.Is(err, ErrPaidPublicationUnavailable) {
			t.Fatalf("job=%+v error=%v", job, err)
		}
	})
}

func TestAtomicPublicationServiceResultProtection(t *testing.T) {
	tests := []struct {
		name   string
		result *Job
	}{
		{"nil_result", nil},
		{
			"wrong_job",
			&Job{ID: 99, Status: StatusOpen},
		},
		{
			"pending_job",
			&Job{ID: 42, Status: StatusPendingPayment},
		},
		{
			"closed_job",
			&Job{ID: 42, Status: StatusClosed},
		},
		{
			"paused_job",
			&Job{ID: 42, Status: StatusPaused},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			repo := &atomicPublicationServiceRepo{
				result: tt.result,
			}

			service := NewService(repo, nil, nil)

			job, err := service.PublishPaidJob(
				context.Background(), 42,
			)

			if job != nil ||
				!errors.Is(err, ErrInvalidStatusTransition) ||
				repo.calls != 1 {
				t.Fatalf(
					"job=%+v error=%v calls=%d",
					job, err, repo.calls,
				)
			}
		})
	}
}

func TestAtomicPublicationServiceFailureProtection(t *testing.T) {
	tests := []struct {
		name     string
		expected error
	}{
		{"unpaid_job", ErrPaidPublicationRequired},
		{"missing_job", ErrJobNotFound},
		{"invalid_status", ErrInvalidStatusTransition},
		{"database_failure", errors.New("database failure")},
		{"counter_failure", errors.New("counter failure")},
		{"commit_failure", errors.New("commit failure")},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			repo := &atomicPublicationServiceRepo{
				err: tt.expected,
			}

			service := NewService(repo, nil, nil)

			job, err := service.PublishPaidJob(
				context.Background(), 42,
			)

			if job != nil ||
				!errors.Is(err, tt.expected) ||
				repo.calls != 1 {
				t.Fatalf(
					"job=%+v error=%v calls=%d",
					job, err, repo.calls,
				)
			}
		})
	}
}
