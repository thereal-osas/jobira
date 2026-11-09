
package recruitment

import (
	"context"
	"errors"
	"sync"
	"testing"
	"time"
)

type mockXPOutboxProcessor struct {
	mu    sync.Mutex
	calls int
	err   error
}

func (m *mockXPOutboxProcessor) ProcessOne(
	ctx context.Context,
) (bool, error) {
	m.mu.Lock()
	defer m.mu.Unlock()

	m.calls++

	if m.err != nil {
		return true, m.err
	}

	return true, nil
}

func (m *mockXPOutboxProcessor) CallCount() int {
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.calls
}

func TestXPOutboxSchedulerProcessesEvents(t *testing.T) {
	processor := &mockXPOutboxProcessor{}

	scheduler := NewXPOutboxScheduler(
		processor,
		5*time.Millisecond,
	)

	ctx, cancel := context.WithTimeout(
		context.Background(),
		100*time.Millisecond,
	)
	defer cancel()

	err := scheduler.Run(ctx)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	if processor.CallCount() == 0 {
		t.Fatal("expected scheduler to process events")
	}
}

func TestXPOutboxSchedulerContinuesAfterWorkerError(t *testing.T) {
	processor := &mockXPOutboxProcessor{
		err: errors.New("temporary database error"),
	}

	scheduler := NewXPOutboxScheduler(
		processor,
		5*time.Millisecond,
	)

	ctx, cancel := context.WithTimeout(
		context.Background(),
		100*time.Millisecond,
	)
	defer cancel()

	err := scheduler.Run(ctx)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	if processor.CallCount() < 2 {
		t.Fatalf(
			"expected repeated processing attempts, got %d",
			processor.CallCount(),
		)
	}
}

func TestXPOutboxSchedulerCancelledContext(t *testing.T) {
	processor := &mockXPOutboxProcessor{}

	scheduler := NewXPOutboxScheduler(
		processor,
		time.Second,
	)

	ctx, cancel := context.WithCancel(
		context.Background(),
	)
	cancel()

	err := scheduler.Run(ctx)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	if processor.CallCount() != 0 {
		t.Fatal("cancelled scheduler must not process events")
	}
}

func TestXPOutboxSchedulerInvalidConfiguration(t *testing.T) {
	tests := []struct {
		name      string
		scheduler *XPOutboxScheduler
	}{
		{
			name:      "nil scheduler",
			scheduler: nil,
		},
		{
			name: "nil processor",
			scheduler: NewXPOutboxScheduler(
				nil,
				time.Second,
			),
		},
		{
			name: "zero interval",
			scheduler: NewXPOutboxScheduler(
				&mockXPOutboxProcessor{},
				0,
			),
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			err := tt.scheduler.Validate()

			if !errors.Is(
				err,
				ErrXPOutboxSchedulerNotConfigured,
			) {
				t.Fatalf(
					"expected configuration error, got %v",
					err,
				)
			}
		})
	}
}

func TestXPOutboxSchedulerRunWithRecovery(t *testing.T) {
	processor := &mockXPOutboxProcessor{}

	scheduler := NewXPOutboxScheduler(
		processor,
		5*time.Millisecond,
	)

	ctx, cancel := context.WithTimeout(
		context.Background(),
		50*time.Millisecond,
	)
	defer cancel()

	err := scheduler.RunWithRecovery(ctx)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	if processor.CallCount() == 0 {
		t.Fatal("expected scheduler activity")
	}
}
