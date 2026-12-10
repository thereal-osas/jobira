package jobalerts

import (
	"context"
	"errors"
	"fmt"
	"time"
)

var ErrJobAlertOutboxWorkerNotConfigured = errors.New(
	"job alert outbox worker is not configured",
)

type JobAlertEventDispatcher interface {
	Dispatch(ctx context.Context, jobID uint) error
}

type JobAlertOutboxWorker struct {
	outbox     JobAlertOutboxRepository
	dispatcher JobAlertEventDispatcher
	lease      time.Duration
}

func NewJobAlertOutboxWorker(
	outbox JobAlertOutboxRepository,
	dispatcher JobAlertEventDispatcher,
	lease time.Duration,
) *JobAlertOutboxWorker {
	return &JobAlertOutboxWorker{
		outbox:     outbox,
		dispatcher: dispatcher,
		lease:      lease,
	}
}

// ProcessOne processes at most one available outbox event.
// processed=false means no event was claimed.
// processed=true means an event was claimed, even if processing failed.
func (w *JobAlertOutboxWorker) ProcessOne(
	ctx context.Context,
) (processed bool, err error) {
	if w == nil ||
		w.outbox == nil ||
		w.dispatcher == nil ||
		w.lease <= 0 {
		return false, ErrJobAlertOutboxWorkerNotConfigured
	}

	if err := ctx.Err(); err != nil {
		return false, err
	}

	item, err := w.outbox.ClaimNext(ctx, w.lease)
	if err != nil {
		return false, fmt.Errorf("claim job alert event: %w", err)
	}

	if item == nil {
		return false, nil
	}

	if item.ID == 0 ||
		item.JobID == 0 ||
		item.Attempts < 1 {
		return true, ErrInvalidJobAlertOutboxItem
	}

	err = w.dispatcher.Dispatch(ctx, item.JobID)

	if err != nil {
		// Record failure even if the original processing context
		// has been cancelled.
		retryCtx, cancel := context.WithTimeout(
			context.WithoutCancel(ctx),
			5*time.Second,
		)
		defer cancel()

		markErr := w.outbox.MarkFailed(
			retryCtx,
			*item,
			err.Error(),
		)

		if markErr != nil {
			return true, errors.Join(
				fmt.Errorf("dispatch job alert: %w", err),
				fmt.Errorf("record job alert retry: %w", markErr),
			)
		}

		return true, fmt.Errorf(
			"dispatch job alert: %w",
			err,
		)
	}

	// A successfully dispatched event must be acknowledged.
	completeCtx, cancel := context.WithTimeout(
		context.WithoutCancel(ctx),
		5*time.Second,
	)
	defer cancel()

	if err := w.outbox.MarkCompleted(
		completeCtx,
		*item,
	); err != nil {
		return true, fmt.Errorf(
			"complete job alert event: %w",
			err,
		)
	}

	return true, nil
}
