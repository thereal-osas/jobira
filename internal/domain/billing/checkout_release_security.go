package billing

import (
	"context"
	"strings"
)

func validateCheckoutRelease(
	ctx context.Context,
	getPlan func(context.Context, uint) (*BillingPlan, error),
	planID uint,
	expectedPriceID string,
) error {
	if getPlan == nil ||
		planID == 0 ||
		strings.TrimSpace(expectedPriceID) == "" {
		return ErrInvalidInput
	}

	if err := ctx.Err(); err != nil {
		return err
	}

	plan, err := getPlan(ctx, planID)
	if err != nil {
		return err
	}

	if plan == nil ||
		plan.ID != planID {
		return ErrPlanNotFound
	}

	if plan.StripePriceID != expectedPriceID {
		return ErrCheckoutSessionError
	}

	if err := ctx.Err(); err != nil {
		return err
	}

	return nil
}
