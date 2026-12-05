package billing

import (
	"strings"

	"github.com/stripe/stripe-go/v86"
	stripeprice "github.com/stripe/stripe-go/v86/price"
)

func verifyCommercialStripePrice(
	price *stripe.Price,
	expectedPriceID string,
	expectedAmount int64,
	interval string,
) (string, error) {
	if price == nil ||
		expectedAmount <= 0 ||
		expectedPriceID == "" ||
		price.ID != expectedPriceID ||
		!price.Active ||
		string(price.Currency) != "gbp" ||
		price.UnitAmount != expectedAmount ||
		string(price.Type) != "recurring" ||
		price.Recurring == nil ||
		price.Recurring.IntervalCount != 1 ||
		price.Product == nil ||
		!strings.HasPrefix(price.Product.ID, "prod_") ||
		len(price.Product.ID) <= 5 ||
		strings.ContainsAny(price.Product.ID, " \t\r\n") {
		return "", ErrInvalidInput
	}

	switch interval {
	case "monthly":
		if string(price.Recurring.Interval) != "month" {
			return "", ErrInvalidInput
		}
	case "annual":
		if string(price.Recurring.Interval) != "year" {
			return "", ErrInvalidInput
		}
	default:
		return "", ErrInvalidInput
	}

	if string(price.Recurring.UsageType) != "licensed" ||
		string(price.BillingScheme) != "per_unit" {
		return "", ErrInvalidInput
	}

	return price.Product.ID, nil
}

func retrieveCommercialStripePrice(
	priceID string,
	amount int64,
	interval string,
) (string, error) {
	price, err := stripeprice.Get(priceID, nil)
	if err != nil {
		return "", err
	}

	return verifyCommercialStripePrice(
		price,
		priceID,
		amount,
		interval,
	)
}
