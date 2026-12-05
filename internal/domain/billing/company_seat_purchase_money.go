package billing

import "time"

func validateBoundCompanySeatMoney(
	evidence companySeatPaymentEvidence,
	expected companySeatPaymentExpectation,
	previousQuantity int64,
	unitAmountPence int,
	prorationAt time.Time,
) error {
	approvedAmount, valid := companySeatPricePence(
		expected.Items.Interval,
	)

	if !valid ||
		unitAmountPence != approvedAmount ||
		previousQuantity < 0 ||
		expected.Items.Quantity <= previousQuantity ||
		expected.Items.Quantity > 2147483643 ||
		prorationAt.IsZero() ||
		prorationAt.Before(expected.PeriodStart) ||
		!prorationAt.Before(expected.PeriodEnd) ||
		prorationAt.After(evidence.PaidAt) {
		return ErrInvalidCompanySeatPayment
	}

	var debit int64
	var credit int64

	for _, line := range evidence.Lines {
		if !line.Proration ||
			line.SubscriptionItemID != expected.Items.SeatItemID ||
			line.PriceID != expected.Items.SeatPriceID ||
			!line.PeriodStart.Equal(prorationAt) ||
			!line.PeriodEnd.Equal(expected.PeriodEnd) {
			return ErrInvalidCompanySeatPayment
		}

		switch {
		case line.Amount > 0:
			if debit != 0 ||
				line.Quantity != expected.Items.Quantity ||
				line.Amount >
					int64(unitAmountPence)*line.Quantity {
				return ErrInvalidCompanySeatPayment
			}

			debit = line.Amount

		case line.Amount < 0:
			if credit != 0 ||
				previousQuantity == 0 ||
				line.Quantity != previousQuantity ||
				line.Amount <
					-int64(unitAmountPence)*previousQuantity {
				return ErrInvalidCompanySeatPayment
			}

			credit = -line.Amount

		default:
			return ErrInvalidCompanySeatPayment
		}
	}

	if debit <= 0 ||
		credit >= debit ||
		(previousQuantity > 0 && credit == 0) {
		return ErrInvalidCompanySeatPayment
	}

	return nil
}
