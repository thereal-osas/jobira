package accountclosure

import (
	"context"
	"errors"
	"strings"
)

var ErrResolutionUnavailable = errors.New(
	"subscription resolution unavailable",
)

type ClosureSubscriptionTarget struct {
	UserID         uint
	SubscriptionID string
	CustomerID     string
}

type ClosureResolutionStore interface {
	LoadClosureSubscription(
		context.Context, uint, string,
	) (ClosureSubscriptionTarget, error)

	SaveClosureCancellation(
		context.Context,
		ClosureSubscriptionTarget,
		SubscriptionCancellationEvidence,
	) error
}

type ClosureSubscriptionResolver interface {
	Resolve(
		context.Context, string, string,
	) (SubscriptionCancellationEvidence, error)
}

type ClosureResolutionWorkflow struct {
	store    ClosureResolutionStore
	resolver ClosureSubscriptionResolver
}

func NewClosureResolutionWorkflow(
	store ClosureResolutionStore,
	resolver ClosureSubscriptionResolver,
) *ClosureResolutionWorkflow {
	return &ClosureResolutionWorkflow{
		store:    store,
		resolver: resolver,
	}
}

func (w *ClosureResolutionWorkflow) Resolve(
	ctx context.Context,
	userID uint,
	subscriptionID string,
) (SubscriptionCancellationEvidence, error) {
	empty := SubscriptionCancellationEvidence{}

	if w == nil || w.store == nil || w.resolver == nil {
		return empty, ErrResolutionUnavailable
	}

	if userID == 0 ||
		!strings.HasPrefix(subscriptionID, "sub_") ||
		len(subscriptionID) <= 4 ||
		strings.TrimSpace(subscriptionID) != subscriptionID {
		return empty, ErrInvalidSubscription
	}

	if err := ctx.Err(); err != nil {
		return empty, err
	}

	target, err := w.store.LoadClosureSubscription(
		ctx, userID, subscriptionID,
	)
	if err != nil {
		return empty, err
	}

	if target.UserID != userID ||
		target.SubscriptionID != subscriptionID ||
		!strings.HasPrefix(target.CustomerID, "cus_") ||
		len(target.CustomerID) <= 4 ||
		strings.TrimSpace(target.CustomerID) != target.CustomerID {
		return empty, ErrInvalidSubscription
	}

	evidence, err := w.resolver.Resolve(
		ctx, target.SubscriptionID, target.CustomerID,
	)
	if err != nil {
		return empty, err
	}

	if evidence.SubscriptionID != target.SubscriptionID ||
		evidence.CustomerID != target.CustomerID {
		return empty, ErrInvalidSubscription
	}

	if !cancellationConfirmed(evidence) {
		return empty, ErrCancellationUnconfirmed
	}

	if err := w.store.SaveClosureCancellation(
		ctx, target, evidence,
	); err != nil {
		return empty, err
	}

	return evidence, nil
}
