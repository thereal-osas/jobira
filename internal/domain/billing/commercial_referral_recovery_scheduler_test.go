package billing

import (
	"context"
	"errors"
	"testing"
	"time"
)

func TestCommercialRecoveryScheduler(t *testing.T) {
	t.Run("release_gate_closed", func(t *testing.T) {
		runCommercialRecoveryScheduler(
			context.Background(), false, time.Millisecond,
			func(context.Context) error {
				t.Fatal("Closed gate executed recovery")
				return nil
			},
		)
	})

	t.Run("invalid_interval", func(t *testing.T) {
		runCommercialRecoveryScheduler(
			context.Background(), true, 0,
			func(context.Context) error {
				t.Fatal("Invalid interval executed recovery")
				return nil
			},
		)
	})

	t.Run("missing_callback", func(t *testing.T) {
		runCommercialRecoveryScheduler(
			context.Background(), true,
			time.Millisecond, nil,
		)
	})

	t.Run("cancelled_context", func(t *testing.T) {
		ctx, cancel := context.WithCancel(context.Background())
		cancel()

		runCommercialRecoveryScheduler(
			ctx, true, time.Millisecond,
			func(context.Context) error {
				t.Fatal("Cancelled worker executed recovery")
				return nil
			},
		)
	})

	t.Run("immediate_recovery", func(t *testing.T) {
		ctx, cancel := context.WithTimeout(
			context.Background(), time.Second,
		)
		defer cancel()

		calls := 0

		runCommercialRecoveryScheduler(
			ctx, true, time.Hour,
			func(context.Context) error {
				calls++
				cancel()
				return nil
			},
		)

		if calls != 1 {
			t.Fatalf("Expected one recovery, got %d", calls)
		}
	})

	t.Run("periodic_recovery", func(t *testing.T) {
		ctx, cancel := context.WithTimeout(
			context.Background(), time.Second,
		)
		defer cancel()

		calls := 0

		runCommercialRecoveryScheduler(
			ctx, true, time.Millisecond,
			func(context.Context) error {
				calls++
				if calls == 3 {
					cancel()
				}
				return nil
			},
		)

		if calls != 3 {
			t.Fatalf("Expected three recoveries, got %d", calls)
		}
	})

	t.Run("failure_retried", func(t *testing.T) {
		ctx, cancel := context.WithTimeout(
			context.Background(), time.Second,
		)
		defer cancel()

		calls := 0

		runCommercialRecoveryScheduler(
			ctx, true, time.Millisecond,
			func(context.Context) error {
				calls++
				if calls == 1 {
					return errors.New("temporary failure")
				}

				cancel()
				return nil
			},
		)

		if calls != 2 {
			t.Fatalf("Expected two attempts, got %d", calls)
		}
	})

	t.Run("bounded_execution", func(t *testing.T) {
		ctx, cancel := context.WithCancel(context.Background())
		defer cancel()

		runCommercialRecoveryScheduler(
			ctx, true, time.Hour,
			func(runCtx context.Context) error {
				defer cancel()

				deadline, ok := runCtx.Deadline()

				if !ok || time.Until(deadline) > 2*time.Minute {
					t.Fatal("Recovery deadline missing")
				}

				return nil
			},
		)
	})

	t.Run("closed_gate_worker_shutdown", func(t *testing.T) {
		if commercialReferralBillingReleased {
			t.Skip("Historical disabled-gate configuration only")
		}

		service := &Service{}

		select {
		case <-service.StartCommercialRecoveryWorker(
			context.Background(),
		):
		case <-time.After(time.Second):
			t.Fatal("Closed worker did not terminate")
		}
	})

	t.Run("nil_service_shutdown", func(t *testing.T) {
		var service *Service

		select {
		case <-service.StartCommercialRecoveryWorker(
			context.Background(),
		):
		case <-time.After(time.Second):
			t.Fatal("Nil service worker did not terminate")
		}
	})
}
