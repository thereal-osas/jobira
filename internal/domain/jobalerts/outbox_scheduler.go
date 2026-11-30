package jobalerts

import (
	"context"
	"errors"
	"log"
	"time"
)

var ErrJobAlertSchedulerNotConfigured = errors.New(
	"job alert scheduler is not configured",
)

type JobAlertOutboxProcessor interface {
	ProcessOne(ctx context.Context) (bool, error)
}

type JobAlertScheduler struct {
	processor JobAlertOutboxProcessor
	interval  time.Duration
}

func NewJobAlertScheduler(
	processor JobAlertOutboxProcessor,
	interval time.Duration,
) *JobAlertScheduler {
	return &JobAlertScheduler{
		processor: processor,
		interval:  interval,
	}
}

// Run processes outbox events until the context is cancelled.
func (s *JobAlertScheduler) Run(ctx context.Context) error {
	if s == nil || s.processor == nil || s.interval <= 0 {
		return ErrJobAlertSchedulerNotConfigured
	}

	if err := ctx.Err(); err != nil {
		return nil
	}

	ticker := time.NewTicker(s.interval)
	defer ticker.Stop()

	for {
		select {
		case <-ctx.Done():
			return nil

		case <-ticker.C:
			processed, err := s.processor.ProcessOne(ctx)

			if err != nil {
				if ctx.Err() != nil {
					return nil
				}

				log.Printf(
					"job radar worker error: %v",
					err,
				)
				continue
			}

			if processed {
				log.Println("job radar event processed")
			}
		}
	}
}
