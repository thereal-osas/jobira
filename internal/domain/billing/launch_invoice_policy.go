package billing

import (
	"time"

	"github.com/rodrigueghenda/jobira/internal/domain/commercialpolicy"
)

type launchInvoiceAuthorization struct {
	BaseAmountPence     int64
	DiscountAmountPence int64
	PayableAmountPence  int64
	DiscountEndsAt      *time.Time
}

func authorizeLaunchInvoice(
	pricing commercialpolicy.LaunchSubscriptionPricing,
	interval string,
	currency string,
	invoiceAt time.Time,
) (launchInvoiceAuthorization, error) {
	var result launchInvoiceAuthorization

	if currency != "gbp" ||
		invoiceAt.IsZero() ||
		pricing.BasePricePence <= 0 ||
		pricing.BasePricePence > 2147483647 {
		return result, ErrInvalidInput
	}

	if interval != "monthly" && interval != "annual" {
		return result, ErrInvalidInput
	}

	result.BaseAmountPence = pricing.BasePricePence
	result.PayableAmountPence = pricing.BasePricePence

	if pricing.DiscountPercentage == 0 {
		if pricing.DiscountAmountPence != 0 ||
			pricing.DiscountEndsAt != nil ||
			pricing.PayablePricePence != pricing.BasePricePence {
			return launchInvoiceAuthorization{}, ErrInvalidInput
		}

		return result, nil
	}

	if interval != "monthly" ||
		pricing.Phase != commercialpolicy.PromotionDiscounted ||
		pricing.DiscountPercentage != 20 ||
		pricing.DiscountEndsAt == nil ||
		!invoiceAt.Before(*pricing.DiscountEndsAt) {
		return launchInvoiceAuthorization{}, ErrInvalidInput
	}

	expectedDiscount := (pricing.BasePricePence*20 + 50) / 100

	if pricing.DiscountAmountPence != expectedDiscount ||
		pricing.PayablePricePence !=
			pricing.BasePricePence-expectedDiscount {
		return launchInvoiceAuthorization{}, ErrInvalidInput
	}

	expiry := pricing.DiscountEndsAt.UTC()

	result.DiscountAmountPence = expectedDiscount
	result.PayableAmountPence =
		pricing.BasePricePence - expectedDiscount
	result.DiscountEndsAt = &expiry

	return result, nil
}
