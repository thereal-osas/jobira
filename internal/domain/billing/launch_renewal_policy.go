package billing

import (
	"time"

	"github.com/rodrigueghenda/jobira/internal/domain/commercialpolicy"
)

type launchRenewalDecision struct {
	DiscountRequired bool
	Authorization    launchInvoiceAuthorization
}

func resolveLaunchRenewalDecision(
	enabled bool,
	launchStart time.Time,
	invoiceAt time.Time,
	interval string,
	tier string,
	currency string,
	baseAmountPence int64,
	accountActive bool,
	planAvailable bool,
	cancellationEffective bool,
) (launchRenewalDecision, error) {
	var result launchRenewalDecision

	if !accountActive ||
		!planAvailable ||
		cancellationEffective ||
		invoiceAt.IsZero() {
		return result, ErrInvalidInput
	}

	pricing, err :=
		commercialpolicy.ResolveLaunchSubscriptionPricing(
			enabled,
			launchStart,
			invoiceAt,
			interval,
			tier,
			baseAmountPence,
		)

	if err != nil {
		return result, err
	}

	authorization, err := authorizeLaunchInvoice(
		pricing,
		interval,
		currency,
		invoiceAt,
	)

	if err != nil {
		return result, err
	}

	result.Authorization = authorization
	result.DiscountRequired =
		authorization.DiscountAmountPence > 0

	return result, nil
}
