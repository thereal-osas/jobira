package recruitment

import (
	"context"
	"errors"
	"fmt"
	"log"
	"time"
)

var ErrXPOutboxSchedulerNotConfigured = errors.New(
	"recruitment XP scheduler is not configured",
)

type XPOutboxProcessor interface {
	ProcessOne(ctx context.Context) (bool, error)
}

type XPOutboxScheduler struct {
	processor XPOutboxProcessor
	interval  time.Duration
}

func NewXPOutboxScheduler(
	processor XPOutboxProcessor,
	interval time.Duration,
) *XPOutboxScheduler {
	return &XPOutboxScheduler{
		processor: processor,
		interval:  interval,
	}
}

// Run polls for recruitment XP events until the context
// is cancelled

func (s *XPOutboxScheduler) Run(ctx context.Context) error {
	if s == nil || s.processor == nil || s.interval <= 0 {
		return ErrXPOutboxSchedulerNotConfigured
	}

	if err := ctx.Err(); err != nil {
		return nil
	}

	ticket := time.NewTicker(s.interval)
	defer ticket.Stop()

	for {
		select {
		case <-ctx.Done():
			return nil

		case <-ticket.C:
			processed, err := s.processor.ProcessOne(ctx)

			if err != nil {
				if ctx.Err() != nil {
					return nil
				}

				log.Printf(
					"recruitment XP worker error: %v",
					err,
				)
				continue
			}

			if processed {
				log.Printf(
					"recruitment XP event processed",
				)
			}
		}

	}
}

// RunWithRecovery allows a caller to restart a scheduler
func (s *XPOutboxScheduler) RunWithRecovery(
	ctx context.Context,
) error {
	if s == nil || s.processor == nil || s.interval <= 0 {
		return ErrXPOutboxSchedulerNotConfigured
	}

	for {
		err := s.Run(ctx)

		if ctx.Err() != nil {
			return nil
		}

		if err == nil {
			return nil
		}

		log.Printf(
			"recruitment XP scheduler stopped %v",
			err,
		)

		select {
		case <-ctx.Done():
			return nil

		case <-time.After(s.interval):
		}
	}
}

func (s *XPOutboxScheduler) Validate() error {
	if s == nil || s.processor == nil || s.interval <= 0 {
		return fmt.Errorf(
			"%w: processor and positive interval required",
			ErrXPOutboxSchedulerNotConfigured,
		)
	}

	return nil
}
