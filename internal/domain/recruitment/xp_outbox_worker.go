package recruitment

import (
	"context"
	"errors"
	"fmt"
	"time"
)

var ErrXPOutboxWorkerNotConfigured = errors.New(
	"recruitment XP outbox worker is not configured",
)

type XPOutboxWorker struct {
	outbox     XPOutboxRepository
	reconciler HiringXPReconciler
	lease      time.Duration
}

func NewXPOutboxWorker(
	outbox XPOutboxRepository,
	reconciler HiringXPReconciler,
	lease time.Duration,
) *XPOutboxWorker {
	return &XPOutboxWorker{
		outbox:     outbox,
		reconciler: reconciler,
		lease:      lease,
	}
}

// ProcessOne processes at most one outbox item.
//
// processed=false means there was no available item.
// processed=true means an item was claimed, even if
// reconciliation or completion subsequently failed.
func (w *XPOutboxWorker) ProcessOne(
	ctx context.Context,
) (processed bool, err error) {
	if w == nil ||
		w.outbox == nil ||
		w.reconciler == nil ||
		w.lease <= 0 {
		return false, ErrXPOutboxWorkerNotConfigured
	}

	if err := ctx.Err(); err != nil {
		return false, err
	}

	item, err := w.outbox.ClaimNext(ctx, w.lease)
	if err != nil {
		return false, fmt.Errorf(
			"claim hiring XP event: %w",
			err,
		)
	}

	if item == nil {
		return false, nil
	}

	if item.ID == 0 ||
		item.HiringOutcomeID == 0 ||
		item.HiringCompanyID == 0 ||
		item.CandidateID == 0 ||
		item.Attempts < 1 {
		return true, ErrInvalidXPOutboxItem
	}

	err = w.reconciler.Reconcile(
		ctx,
		item.HiringCompanyID,
		item.CandidateID,
	)
	if err != nil {
		// Use a fresh bounded context for failure bookkeeping.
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
				fmt.Errorf("reconcile hiring XP: %w", err),
				fmt.Errorf("record hiring XP retry %w", markErr),
			)
		}

		return true, fmt.Errorf(
			"reconcile hiring XP %w",
			err,
		)

	}

	// A successful reconciliation must be acknowledged.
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
			"complete hiring XP event: %w",
			err,
		)
	}

	return true, nil

}
