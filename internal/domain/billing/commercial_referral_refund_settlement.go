package billing

import (
	"context"

	"github.com/stripe/stripe-go/v86"
	striperefund "github.com/stripe/stripe-go/v86/refund"
)

func commercialSettledRefundTotal(
	captured int64,
	amounts []int64,
) bool {
	if captured <= 0 {
		return false
	}

	var total int64

	for _, amount := range amounts {
		if amount <= 0 || amount > captured-total {
			return false
		}

		total += amount
	}

	return total == captured
}

func verifyCommercialRefundSettlement(
	ctx context.Context,
	charge *stripe.Charge,
) (bool, error) {
	if !commercialChargeFullyRefunded(charge) {
		return false, nil
	}

	if charge.ID == "" {
		return false, ErrWebhookInvalid
	}

	params := &stripe.RefundListParams{
		Charge: stripe.String(charge.ID),
	}

	params.Context = ctx

	iterator := striperefund.List(params)

	amounts := make([]int64, 0)
	seen := make(map[string]bool)

	for iterator.Next() {
		refund := iterator.Refund()

		if refund == nil ||
			refund.ID == "" ||
			seen[refund.ID] ||
			refund.Charge == nil ||
			refund.Charge.ID != charge.ID ||
			refund.Currency != charge.Currency {
			return false, ErrWebhookInvalid
		}

		seen[refund.ID] = true

		if string(refund.Status) == "succeeded" {
			amounts = append(amounts, refund.Amount)
		}
	}

	if err := iterator.Err(); err != nil {
		return false, err
	}

	if !commercialSettledRefundTotal(
		charge.AmountCaptured, amounts,
	) {
		// Do not acknowledge a full reversal while
		// settlement remains unconfirmed.
		return false, ErrWebhookInvalid
	}

	return true, nil
}
