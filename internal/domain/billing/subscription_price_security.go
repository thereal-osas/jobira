package billing

import (
	"errors"
	"strings"

	"github.com/stripe/stripe-go/v86"
)

var ErrSubscriptionPriceMismatch = errors.New(
	"stripe subscription price does not match purchased plan",
)

func validateSubscriptionPrice(
	subscription *stripe.Subscription,
	expectedPriceID string,
) error {
	if strings.TrimSpace(expectedPriceID) == "" {
		return ErrStripePriceMissing
	}

	if subscription == nil ||
		subscription.Items == nil ||
		len(subscription.Items.Data) != 1 {
		return ErrSubscriptionPriceMismatch
	}

	item := subscription.Items.Data[0]

	if item == nil ||
		item.Price == nil ||
		strings.TrimSpace(item.Price.ID) == "" {
		return ErrSubscriptionPriceMismatch
	}

	if item.Price.ID != expectedPriceID {
		return ErrSubscriptionPriceMismatch
	}

	if item.Quantity != 1 {
		return ErrSubscriptionPriceMismatch
	}

	return nil
}
