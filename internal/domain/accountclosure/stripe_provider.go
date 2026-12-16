package accountclosure

import (
	"context"
	"errors"
	"strings"

	stripe "github.com/stripe/stripe-go/v86"
	stripesubscription "github.com/stripe/stripe-go/v86/subscription"
)

type StripeCancellationProvider struct{}

var _ SubscriptionCancellationProvider = (*StripeCancellationProvider)(nil)

func NewStripeCancellationProvider() *StripeCancellationProvider {
	return &StripeCancellationProvider{}
}

func stripeCancellationEvidence(
	subscription *stripe.Subscription,
) (SubscriptionCancellationEvidence, error) {
	if subscription == nil ||
		subscription.Customer == nil ||
		subscription.ID == "" ||
		subscription.Customer.ID == "" {
		return SubscriptionCancellationEvidence{}, ErrInvalidSubscription
	}

	return SubscriptionCancellationEvidence{
		SubscriptionID:    subscription.ID,
		CustomerID:        subscription.Customer.ID,
		Status:            string(subscription.Status),
		CancelAtPeriodEnd: subscription.CancelAtPeriodEnd,
		CancelAt:          subscription.CancelAt,
	}, nil
}

func (p *StripeCancellationProvider) GetSubscription(
	ctx context.Context,
	subscriptionID string,
) (SubscriptionCancellationEvidence, error) {
	if err := ctx.Err(); err != nil {
		return SubscriptionCancellationEvidence{}, err
	}

	if !strings.HasPrefix(subscriptionID, "sub_") ||
		len(subscriptionID) <= 4 ||
		strings.TrimSpace(subscriptionID) != subscriptionID {
		return SubscriptionCancellationEvidence{}, ErrInvalidSubscription
	}

	params := &stripe.SubscriptionParams{}
	params.Context = ctx

	subscription, err := stripesubscription.Get(subscriptionID, params)
	if err != nil {
		return SubscriptionCancellationEvidence{}, err
	}

	return stripeCancellationEvidence(subscription)
}

func (p *StripeCancellationProvider) ScheduleCancellation(
	ctx context.Context,
	subscriptionID string,
	idempotencyKey string,
) (SubscriptionCancellationEvidence, error) {
	if err := ctx.Err(); err != nil {
		return SubscriptionCancellationEvidence{}, err
	}

	if !strings.HasPrefix(subscriptionID, "sub_") ||
		len(subscriptionID) <= 4 ||
		strings.TrimSpace(subscriptionID) != subscriptionID {
		return SubscriptionCancellationEvidence{}, ErrInvalidSubscription
	}

	if idempotencyKey != "jobira-closure-"+subscriptionID {
		return SubscriptionCancellationEvidence{},
			errors.New("invalid closure idempotency key")
	}

	params := &stripe.SubscriptionParams{
		CancelAtPeriodEnd: stripe.Bool(true),
	}

	params.Context = ctx
	params.SetIdempotencyKey(idempotencyKey)

	subscription, err := stripesubscription.Update(
		subscriptionID,
		params,
	)

	if err != nil {
		return SubscriptionCancellationEvidence{}, err
	}

	return stripeCancellationEvidence(subscription)
}
