package billing

import (
	"context"
	"database/sql"
	"errors"
	"strings"
	"time"
)

func companySeatInvoiceHasProration(
	evidence companySeatPaymentEvidence,
) bool {
	for _, line := range evidence.Lines {
		if line.Proration {
			return true
		}
	}

	return false
}

func previousPaidCompanySeatQuantity(
	ctx context.Context,
	tx *sql.Tx,
	expected companySeatPaymentExpectation,
) (int64, error) {
	var quantity int64

	err := tx.QueryRowContext(ctx, `
        SELECT quantity
        FROM company_paid_seat_entitlements
        WHERE user_id = $1
          AND plan_id = $2
          AND stripe_subscription_id = $3
          AND stripe_subscription_item_id = $4
          AND stripe_price_id = $5
          AND billing_interval = $6
          AND paid_period_end = $7
          AND paid_period_end > NOW()
        FOR UPDATE
    `,
		expected.UserID,
		expected.PlanID,
		expected.SubscriptionID,
		expected.Items.SeatItemID,
		expected.Items.SeatPriceID,
		expected.Items.Interval,
		expected.PeriodEnd,
	).Scan(&quantity)

	if errors.Is(err, sql.ErrNoRows) {
		return 0, nil
	}

	if err != nil {
		return 0, err
	}

	if quantity <= 0 || quantity > 2147483643 {
		return 0, ErrInvalidCompanySeatPayment
	}

	return quantity, nil
}

func verifyCompanySeatProration(
	evidence companySeatPaymentEvidence,
	expected companySeatPaymentExpectation,
	previousQuantity int64,
	now time.Time,
) (*verifiedCompanySeatPayment, error) {
	if previousQuantity < 0 ||
		previousQuantity >= expected.Items.Quantity ||
		expected.Items.Quantity > 2147483643 ||
		strings.TrimSpace(expected.Items.SeatItemID) == "" {
		return nil, ErrInvalidCompanySeatPayment
	}

	var positive *companySeatInvoiceLine
	var negative *companySeatInvoiceLine

	for i := range evidence.Lines {
		line := &evidence.Lines[i]

		// This path is exclusively for seat-only changes.
		if line.PriceID != expected.Items.SeatPriceID ||
			line.SubscriptionItemID != expected.Items.SeatItemID ||
			!line.Proration ||
			!line.PeriodEnd.Equal(expected.PeriodEnd) ||
			line.PeriodStart.Before(expected.PeriodStart) ||
			!line.PeriodStart.Before(expected.PeriodEnd) ||
			line.PeriodStart.After(evidence.PaidAt) {
			return nil, ErrInvalidCompanySeatPayment
		}

		switch {
		case line.Amount > 0:
			if positive != nil ||
				line.Quantity != expected.Items.Quantity {
				return nil, ErrInvalidCompanySeatPayment
			}

			positive = line

		case line.Amount < 0:
			if negative != nil ||
				previousQuantity == 0 ||
				line.Quantity != previousQuantity {
				return nil, ErrInvalidCompanySeatPayment
			}

			negative = line

		default:
			return nil, ErrInvalidCompanySeatPayment
		}
	}

	if positive == nil {
		return nil, ErrInvalidCompanySeatPayment
	}

	if previousQuantity > 0 && negative == nil {
		return nil, ErrInvalidCompanySeatPayment
	}

	if previousQuantity == 0 && negative != nil {
		return nil, ErrInvalidCompanySeatPayment
	}

	if negative != nil {
		if !negative.PeriodStart.Equal(positive.PeriodStart) ||
			negative.Amount <= -positive.Amount {
			return nil, ErrInvalidCompanySeatPayment
		}
	}

	// Reuse the existing identity, paid status, currency,
	// quantity and billing period verification.
	// Only normalize the already reconciled seat lines.
	normalized := evidence

	normalized.Lines = []companySeatInvoiceLine{
		{
			SubscriptionItemID: expected.Items.SeatItemID,
			PriceID:            expected.Items.SeatPriceID,
			Quantity:           expected.Items.Quantity,
			Amount:             positive.Amount,
			PeriodStart:        expected.PeriodStart,
			PeriodEnd:          expected.PeriodEnd,
			Proration:          false,
		},
	}

	return verifyCompanySeatPayment(
		normalized,
		expected,
		now,
	)
}
