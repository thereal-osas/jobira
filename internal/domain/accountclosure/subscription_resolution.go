package accountclosure

import (
	"context"
	"errors"
	"strings"
)

var ErrCancellationUnconfirmed = errors.New(
	"subscription cancellation not confirmed",
)

var ErrInvalidSubscription = errors.New(
	"invalid subscription identity",
)

type SubscriptionCancellationEvidence struct {
	SubscriptionID    string
	CustomerID        string
	Status            string
	CancelAtPeriodEnd bool
	CancelAt          int64
}

type SubscriptionCancellationProvider interface {
	GetSubscription(
		context.Context, string,
	) (SubscriptionCancellationEvidence, error)

	ScheduleCancellation(
		context.Context, string, string,
	) (SubscriptionCancellationEvidence, error)
}

type SubscriptionCancellationService struct {
	provider SubscriptionCancellationProvider
}

func NewSubscriptionCancellationService(
	provider SubscriptionCancellationProvider,
) *SubscriptionCancellationService {
	return &SubscriptionCancellationService{
		provider: provider,
	}
}

func (s *SubscriptionCancellationService) Resolve(
	ctx context.Context,
	subscriptionID string,
	customerID string,
) (SubscriptionCancellationEvidence, error) {
	empty := SubscriptionCancellationEvidence{}

	if s == nil || s.provider == nil ||
		!strings.HasPrefix(subscriptionID, "sub_") ||
		!strings.HasPrefix(customerID, "cus_") ||
		strings.TrimSpace(subscriptionID) != subscriptionID ||
		strings.TrimSpace(customerID) != customerID ||
		len(subscriptionID) <= 4 ||
		len(customerID) <= 4 {
		return empty, ErrInvalidSubscription
	}

	if err := ctx.Err(); err != nil {
		return empty, err
	}

	evidence, err := s.provider.GetSubscription(
		ctx, subscriptionID,
	)
	if err != nil {
		return empty, err
	}

	if evidence.SubscriptionID != subscriptionID ||
		evidence.CustomerID != customerID {
		return empty, ErrInvalidSubscription
	}

	if cancellationConfirmed(evidence) {
		return evidence, nil
	}

	evidence, err = s.provider.ScheduleCancellation(
		ctx, subscriptionID,
		"jobira-closure-"+subscriptionID,
	)
	if err != nil {
		return empty, err
	}

	if evidence.SubscriptionID != subscriptionID ||
		evidence.CustomerID != customerID {
		return empty, ErrInvalidSubscription
	}

	if !cancellationConfirmed(evidence) {
		return empty, ErrCancellationUnconfirmed
	}

	return evidence, nil
}

func cancellationConfirmed(
	evidence SubscriptionCancellationEvidence,
) bool {
	if evidence.Status == "canceled" ||
		evidence.Status == "incomplete_expired" {
		return true
	}

	switch evidence.Status {
	case "active", "trialing", "past_due",
		"unpaid", "incomplete", "paused":
		return evidence.CancelAtPeriodEnd ||
			evidence.CancelAt > 0
	default:
		return false
	}
}
