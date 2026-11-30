package jobalerts

import (
	"context"
	"errors"
	"testing"
	"time"
)

type mockRadarOutboxRepository struct {
	item        *JobAlertOutboxItem
	claimErr    error
	completeErr error
	failErr     error

	claimed   int
	completed int
	failed    int
	reason    string
}

func (m *mockRadarOutboxRepository) ClaimNext(
	ctx context.Context,
	lease time.Duration,
) (*JobAlertOutboxItem, error) {
	m.claimed++
	return m.item, m.claimErr
}

func (m *mockRadarOutboxRepository) MarkCompleted(
	ctx context.Context,
	item JobAlertOutboxItem,
) error {
	m.completed++
	return m.completeErr
}

func (m *mockRadarOutboxRepository) MarkFailed(
	ctx context.Context,
	item JobAlertOutboxItem,
	reason string,
) error {
	m.failed++
	m.reason = reason
	return m.failErr
}

type mockRadarEventDispatcher struct {
	err   error
	calls int
	jobID uint
}

func (m *mockRadarEventDispatcher) Dispatch(
	ctx context.Context,
	jobID uint,
) error {
	m.calls++
	m.jobID = jobID
	return m.err
}

func TestJobAlertOutboxWorkerSuccess(t *testing.T) {
	repo := &mockRadarOutboxRepository{
		item: &JobAlertOutboxItem{
			ID:       1,
			JobID:    100,
			Attempts: 1,
		},
	}

	dispatcher := &mockRadarEventDispatcher{}

	worker := NewJobAlertOutboxWorker(
		repo,
		dispatcher,
		30*time.Second,
	)

	processed, err := worker.ProcessOne(context.Background())

	if err != nil {
		t.Fatal(err)
	}
	if !processed {
		t.Fatal("expected event to be processed")
	}
	if dispatcher.calls != 1 || dispatcher.jobID != 100 {
		t.Fatalf("unexpected dispatch: %+v", dispatcher)
	}
	if repo.completed != 1 || repo.failed != 0 {
		t.Fatalf("unexpected outbox state: %+v", repo)
	}
}

func TestJobAlertOutboxWorkerEmptyQueue(t *testing.T) {
	repo := &mockRadarOutboxRepository{}
	dispatcher := &mockRadarEventDispatcher{}

	worker := NewJobAlertOutboxWorker(
		repo,
		dispatcher,
		30*time.Second,
	)

	processed, err := worker.ProcessOne(context.Background())

	if err != nil {
		t.Fatal(err)
	}
	if processed {
		t.Fatal("empty queue must return processed=false")
	}
	if dispatcher.calls != 0 {
		t.Fatal("dispatcher called for empty queue")
	}
}

func TestJobAlertOutboxWorkerDispatchFailure(t *testing.T) {
	repo := &mockRadarOutboxRepository{
		item: &JobAlertOutboxItem{
			ID:       2,
			JobID:    200,
			Attempts: 1,
		},
	}

	dispatcher := &mockRadarEventDispatcher{
		err: errors.New("notification delivery failed"),
	}

	worker := NewJobAlertOutboxWorker(
		repo,
		dispatcher,
		30*time.Second,
	)

	processed, err := worker.ProcessOne(context.Background())

	if !processed || err == nil {
		t.Fatalf("expected processed failure, got %v, %v", processed, err)
	}
	if repo.failed != 1 || repo.completed != 0 {
		t.Fatalf("expected retry bookkeeping: %+v", repo)
	}
	if repo.reason != "notification delivery failed" {
		t.Fatalf("unexpected retry reason: %q", repo.reason)
	}
}

func TestJobAlertOutboxWorkerRetryBookkeepingFailure(t *testing.T) {
	repo := &mockRadarOutboxRepository{
		item: &JobAlertOutboxItem{
			ID:       3,
			JobID:    300,
			Attempts: 1,
		},
		failErr: ErrJobAlertOutboxLeaseLost,
	}

	dispatcher := &mockRadarEventDispatcher{
		err: errors.New("notification unavailable"),
	}

	worker := NewJobAlertOutboxWorker(
		repo,
		dispatcher,
		30*time.Second,
	)

	processed, err := worker.ProcessOne(context.Background())

	if !processed {
		t.Fatal("expected claimed event")
	}
	if !errors.Is(err, ErrJobAlertOutboxLeaseLost) {
		t.Fatalf("expected lease error, got %v", err)
	}
	if repo.failed != 1 || repo.completed != 0 {
		t.Fatalf("unexpected bookkeeping: %+v", repo)
	}
}

func TestJobAlertOutboxWorkerStaleCompletion(t *testing.T) {
	repo := &mockRadarOutboxRepository{
		item: &JobAlertOutboxItem{
			ID:       4,
			JobID:    400,
			Attempts: 1,
		},
		completeErr: ErrJobAlertOutboxLeaseLost,
	}

	dispatcher := &mockRadarEventDispatcher{}

	worker := NewJobAlertOutboxWorker(
		repo,
		dispatcher,
		30*time.Second,
	)

	processed, err := worker.ProcessOne(context.Background())

	if !processed {
		t.Fatal("expected claimed event")
	}
	if !errors.Is(err, ErrJobAlertOutboxLeaseLost) {
		t.Fatalf("expected stale lease error, got %v", err)
	}
	if repo.completed != 1 {
		t.Fatalf("expected completion attempt, got %d", repo.completed)
	}
}

func TestJobAlertOutboxWorkerInvalidConfiguration(t *testing.T) {
	var worker *JobAlertOutboxWorker

	processed, err := worker.ProcessOne(context.Background())

	if processed {
		t.Fatal("invalid worker must not process")
	}
	if !errors.Is(err, ErrJobAlertOutboxWorkerNotConfigured) {
		t.Fatalf("unexpected error: %v", err)
	}
}
