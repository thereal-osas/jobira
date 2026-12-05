package billing

import (
	"context"
	"log"
	"time"
)

func runCommercialRecoveryScheduler(
	ctx context.Context,
	enabled bool,
	interval time.Duration,
	reconcile func(context.Context) error,
) {
	if !enabled || interval <= 0 || reconcile == nil {
		return
	}

	ticker := time.NewTicker(interval)
	defer ticker.Stop()

	for {
		if ctx.Err() != nil {
			return
		}

		runCtx, cancel := context.WithTimeout(
			ctx, 2*time.Minute,
		)

		err := reconcile(runCtx)
		cancel()

		if err != nil && ctx.Err() == nil {
			log.Println(
				"commercial referral recovery requires retry",
			)
		}

		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
		}
	}
}

func (s *Service) StartCommercialRecoveryWorker(
	ctx context.Context,
) <-chan struct{} {
	done := make(chan struct{})

	if !commercialReferralBillingReleased || s == nil {
		close(done)
		return done
	}

	go func() {
		defer close(done)

		runCommercialRecoveryScheduler(
			ctx,
			commercialReferralBillingReleased,
			5*time.Minute,
			s.reconcileRevokedCommercialReservations,
		)
	}()

	return done
}
