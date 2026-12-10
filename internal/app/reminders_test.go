package app

import (
	"context"
	"errors"
	"sync/atomic"
	"testing"
	"time"
)

type fakeReminderProcessor struct {
	calls atomic.Int32
	err   error
}

func (f *fakeReminderProcessor) ProcessBookingReminders(
	ctx context.Context,
	now time.Time,
) error {
	f.calls.Add(1)
	return f.err
}

func TestRunReminderLoop_ZeroIntervalReturnsImmediately(t *testing.T) {
	processor := &fakeReminderProcessor{}

	done := make(chan struct{})
	go func() {
		runReminderLoop(
			context.Background(),
			0,
			processor,
			time.Now,
		)
		close(done)
	}()

	select {
	case <-done:
	case <-time.After(time.Second):
		t.Fatal("expected loop to return when disabled")
	}

	if processor.calls.Load() != 0 {
		t.Fatalf(
			"expected no calls, got %d",
			processor.calls.Load(),
		)
	}
}

func TestRunReminderLoop_TicksUntilCancelled(t *testing.T) {
	processor := &fakeReminderProcessor{
		err: errors.New("temporary failure"),
	}

	ctx, cancel := context.WithCancel(context.Background())

	done := make(chan struct{})
	go func() {
		runReminderLoop(
			ctx,
			5*time.Millisecond,
			processor,
			time.Now,
		)
		close(done)
	}()

	deadline := time.After(time.Second)
	for processor.calls.Load() < 2 {
		select {
		case <-deadline:
			t.Fatal("expected repeated calls despite errors")
		case <-time.After(5 * time.Millisecond):
		}
	}

	cancel()

	select {
	case <-done:
	case <-time.After(time.Second):
		t.Fatal("expected loop to stop on cancel")
	}
}
