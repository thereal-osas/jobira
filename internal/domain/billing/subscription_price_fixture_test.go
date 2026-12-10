package billing

import (
	"time"

	"github.com/stripe/stripe-go/v86"
)

const activationFixturePriceID = "price_activation_test"

func activationPriceFixture(
	start time.Time,
	end time.Time,
) *stripe.Subscription {
	subscription := testStripeSubscription(start, end)

	for _, item := range subscription.Items.Data {
		item.Price = &stripe.Price{
			ID: activationFixturePriceID,
		}
		item.Quantity = 1
	}

	return subscription
}
