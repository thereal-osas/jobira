package app

import (
	"context"
	"testing"
	"time"

	billingdomain "github.com/rodrigueghenda/jobira/internal/domain/billing"
)

func TestCommercialRecoveryWorkerLifecycle(t *testing.T) {
	verifyStopped := func(
		t *testing.T,
		done <-chan struct{},
	) {
		t.Helper()

		select {
		case <-done:
		case <-time.After(time.Second):
			t.Fatal("Recovery worker did not terminate")
		}
	}

	t.Run("nil_application", func(t *testing.T) {
		var application *App

		verifyStopped(t,
			application.StartCommercialRecoveryWorker(
				context.Background(),
			),
		)
	})

	t.Run("missing_billing_service", func(t *testing.T) {
		application := &App{}

		verifyStopped(t,
			application.StartCommercialRecoveryWorker(
				context.Background(),
			),
		)
	})

	t.Run("financial_worker_context_shutdown", func(t *testing.T) {
		ctx, cancel := context.WithCancel(context.Background())
		defer cancel()

		application := &App{
			billingService: &billingdomain.Service{},
		}

		done := application.StartCommercialRecoveryWorker(ctx)
		cancel()
		verifyStopped(t, done)
	})

	t.Run("cancelled_application_context", func(t *testing.T) {
		ctx, cancel := context.WithCancel(
			context.Background(),
		)
		cancel()

		application := &App{
			billingService: &billingdomain.Service{},
		}

		verifyStopped(t,
			application.StartCommercialRecoveryWorker(ctx),
		)
	})

	t.Run("independent_shutdown_channels", func(t *testing.T) {
		application := &App{}

		first := application.StartCommercialRecoveryWorker(
			context.Background(),
		)

		second := application.StartCommercialRecoveryWorker(
			context.Background(),
		)

		if first == second {
			t.Fatal("Shutdown channels unexpectedly shared")
		}

		verifyStopped(t, first)
		verifyStopped(t, second)
	})
}
