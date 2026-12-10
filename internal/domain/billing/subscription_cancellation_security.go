package billing

import (
	"time"

	"github.com/stripe/stripe-go/v86"
)

// resolveSubscriptionCancellation normalises Stripe's
// cancellation state and determines the effective deadline.
func resolveSubscriptionCancellation(
	subscription *stripe.Subscription,
) (string, *time.Time, error) {

	if subscription == nil {
		return "", nil, ErrWebhookInvalid
	}

	status := string(subscription.Status)

	switch status {
	case "canceled":
		return "cancelled", nil, nil

	case "active", "trialing", "past_due",
		"unpaid", "incomplete", "incomplete_expired",
		"paused":
		// Recognised Stripe subscription states.

	default:
		return "", nil, ErrWebhookInvalid
	}

	if subscription.CancelAt < 0 {
		return "", nil, ErrWebhookInvalid
	}

	var cancelAt *time.Time

	if subscription.CancelAt > 0 {
		deadline := time.Unix(
			subscription.CancelAt,
			0,
		).UTC()

		cancelAt = &deadline
	}

	if subscription.CancelAtPeriodEnd {
		_, periodEnd, err := subscriptionPeriod(
			subscription,
		)

		if err != nil {
			return "", nil, err
		}

		if cancelAt == nil || periodEnd.Before(*cancelAt) {
			deadline := periodEnd.UTC()
			cancelAt = &deadline
		}
	}

	return status, cancelAt, nil
}
