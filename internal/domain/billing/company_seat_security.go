package billing

import (
	"errors"
	"strings"

	"github.com/stripe/stripe-go/v86"
)

var ErrInvalidCompanySeatItems = errors.New(
	"invalid company subscription seat items",
)

func companySeatPricePence(interval string) (int, bool) {
	switch interval {
	case "monthly":
		return 299, true
	case "annual":
		return 2990, true
	default:
		return 0, false
	}
}

func validateCompanySeatItems(
	subscription *stripe.Subscription,
	family string,
	interval string,
	basePriceID string,
	seatPriceID string,
) (int64, error) {
	if subscription == nil ||
		subscription.Items == nil ||
		subscription.Items.HasMore ||
		strings.TrimSpace(basePriceID) == "" {
		return 0, ErrInvalidCompanySeatItems
	}

	if _, valid := companySeatPricePence(interval); !valid {
		return 0, ErrInvalidCompanySeatItems
	}

	if seatPriceID != "" && basePriceID == seatPriceID {
		return 0, ErrInvalidCompanySeatItems
	}

	baseFound := false
	seatFound := false
	var quantity int64

	for _, item := range subscription.Items.Data {
		if item == nil ||
			item.Price == nil ||
			strings.TrimSpace(item.Price.ID) == "" {
			return 0, ErrInvalidCompanySeatItems
		}

		switch item.Price.ID {
		case basePriceID:
			if baseFound || item.Quantity != 1 {
				return 0, ErrInvalidCompanySeatItems
			}

			baseFound = true

		case seatPriceID:
			if family != "company" ||
				seatPriceID == "" ||
				seatFound ||
				item.Quantity <= 0 ||
				item.Quantity > 2147483643 ||
				strings.TrimSpace(item.ID) == "" {
				return 0, ErrInvalidCompanySeatItems
			}

			seatFound = true
			quantity = item.Quantity

		default:
			return 0, ErrInvalidCompanySeatItems
		}
	}

	if !baseFound {
		return 0, ErrInvalidCompanySeatItems
	}

	return quantity, nil
}
