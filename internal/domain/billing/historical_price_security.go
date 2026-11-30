package billing

import (
	"context"
	"database/sql"
	"errors"

	"github.com/stripe/stripe-go/v86"
)

// historicalPlanReader is deliberately separate from the
// active-plan purchase and renewal repository contract.
type historicalPlanReader interface {
	GetHistoricalPlanByID(context.Context, uint) (*BillingPlan, error)
}

func (r *SQLRepository) GetHistoricalPlanByID(
	ctx context.Context,
	planID uint,
) (*BillingPlan, error) {
	if planID == 0 {
		return nil, ErrInvalidInput
	}

	const query = `
        SELECT id, name, role_type, price_pence,
               COALESCE(stripe_price_id, '')
        FROM subscription_plans
        WHERE id = $1
        LIMIT 1
    `

	var plan BillingPlan

	err := r.db.QueryRowContext(ctx, query, planID).Scan(
		&plan.ID,
		&plan.Name,
		&plan.RoleType,
		&plan.PricePence,
		&plan.StripePriceID,
	)

	if errors.Is(err, sql.ErrNoRows) {
		return nil, ErrPlanNotFound
	}

	if err != nil {
		return nil, err
	}

	return &plan, nil
}

// Historical verification never activates or renews a subscription.
func (s *Service) verifyHistoricalSubscriptionPrice(
	ctx context.Context,
	planID uint,
	subscription *stripe.Subscription,
) error {
	if planID == 0 {
		return ErrInvalidInput
	}

	if err := ctx.Err(); err != nil {
		return err
	}

	if subscription == nil ||
		subscription.Status != stripe.SubscriptionStatusCanceled {
		return ErrWebhookInvalid
	}

	reader, ok := s.repo.(historicalPlanReader)
	if !ok {
		// Repositories without historical lookup retain the
		// existing restrictive active-plan verification.
		return s.verifyPurchasedSubscriptionPrice(
			ctx, planID, subscription,
		)
	}

	plan, err := reader.GetHistoricalPlanByID(ctx, planID)
	if err != nil {
		return err
	}

	if plan == nil || plan.ID != planID {
		return ErrPlanNotFound
	}

	return validateSubscriptionPrice(
		subscription,
		plan.StripePriceID,
	)
}
