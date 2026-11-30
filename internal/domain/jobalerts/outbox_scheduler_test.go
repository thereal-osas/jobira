package jobalerts

import (
	"context"
	"errors"
	"sync"
	"testing"
	"time"
)

type mockRadarSchedulerProcessor struct {
	mu     sync.Mutex
	calls  int
	failOn int
	called chan struct{}
}

func (m *mockRadarSchedulerProcessor) ProcessOne(
	ctx context.Context,
) (bool, error) {
	m.mu.Lock()
	m.calls++
	call := m.calls
	m.mu.Unlock()

	select {
	case m.called <- struct{}{}:
	default:
	}

	if call == m.failOn {
		return true, errors.New("temporary processing failure")
	}

	return true, nil
}

func (m *mockRadarSchedulerProcessor) CallCount() int {
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.calls
}

func TestJobAlertSchedulerInvalidConfiguration(t *testing.T) {
	var scheduler *JobAlertScheduler

	if !errors.Is(
		scheduler.Run(context.Background()),
		ErrJobAlertSchedulerNotConfigured,
	) {
		t.Fatal("expected configuration error")
	}

	scheduler = NewJobAlertScheduler(nil, time.Millisecond)

	if !errors.Is(
		scheduler.Run(context.Background()),
		ErrJobAlertSchedulerNotConfigured,
	) {
		t.Fatal("expected missing processor error")
	}

	processor := &mockRadarSchedulerProcessor{
		called: make(chan struct{}, 10),
	}

	scheduler = NewJobAlertScheduler(processor, 0)

	if !errors.Is(
		scheduler.Run(context.Background()),
		ErrJobAlertSchedulerNotConfigured,
	) {
		t.Fatal("expected invalid interval error")
	}
}

func TestJobAlertSchedulerCancelledContext(t *testing.T) {
	processor := &mockRadarSchedulerProcessor{
		called: make(chan struct{}, 10),
	}

	ctx, cancel := context.WithCancel(context.Background())
	cancel()

	scheduler := NewJobAlertScheduler(
		processor,
		time.Millisecond,
	)

	if err := scheduler.Run(ctx); err != nil {
		t.Fatal(err)
	}

	if processor.CallCount() != 0 {
		t.Fatal("cancelled scheduler processed an event")
	}
}

func TestJobAlertSchedulerPollingAndShutdown(t *testing.T) {
	processor := &mockRadarSchedulerProcessor{
		called: make(chan struct{}, 10),
	}

	scheduler := NewJobAlertScheduler(
		processor,
		5*time.Millisecond,
	)

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	done := make(chan error, 1)

	go func() {
		done <- scheduler.Run(ctx)
	}()

	for i := 0; i < 2; i++ {
		select {
		case <-processor.called:
		case <-time.After(2 * time.Second):
			t.Fatal("scheduler did not poll")
		}
	}

	cancel()

	select {
	case err := <-done:
		if err != nil {
			t.Fatal(err)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("scheduler did not shut down")
	}

	if processor.CallCount() < 2 {
		t.Fatal("expected repeated polling")
	}
}

func TestJobAlertSchedulerContinuesAfterError(t *testing.T) {
	processor := &mockRadarSchedulerProcessor{
		called: make(chan struct{}, 10),
		failOn: 1,
	}

	scheduler := NewJobAlertScheduler(
		processor,
		5*time.Millisecond,
	)

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	done := make(chan error, 1)

	go func() {
		done <- scheduler.Run(ctx)
	}()

	for i := 0; i < 2; i++ {
		select {
		case <-processor.called:
		case <-time.After(2 * time.Second):
			t.Fatal("scheduler stopped after processing error")
		}
	}

	cancel()

	select {
	case err := <-done:
		if err != nil {
			t.Fatal(err)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("scheduler did not stop")
	}

	if processor.CallCount() < 2 {
		t.Fatal("scheduler failed to continue after error")
	}
}
