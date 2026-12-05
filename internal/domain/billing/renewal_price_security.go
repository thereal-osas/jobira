package billing

import (
	"context"
	"strings"

	"github.com/stripe/stripe-go/v86"
)

func (s *Service) resolveRenewalPlan(
	ctx context.Context,
	subscription *stripe.Subscription,
) (*BillingPlan, error) {
	if subscription != nil &&
		subscription.Items != nil &&
		len(subscription.Items.Data) > 1 {

		lookup, err := companySeatCatalogueLookup(s.repo)
		if err != nil {
			return nil, err
		}

		resolved, err := resolveCompanySeatSubscription(
			ctx, subscription, lookup,
		)
		if err != nil {
			return nil, err
		}

		if resolved == nil || resolved.Quantity <= 0 {
			return nil, ErrInvalidCompanySeatItems
		}

		plan, err := s.repo.GetPlanByStripePriceID(
			ctx, resolved.BasePriceID,
		)
		if err != nil {
			return nil, err
		}

		if plan == nil ||
			plan.ID != resolved.PlanID ||
			plan.StripePriceID != resolved.BasePriceID {
			return nil, ErrSubscriptionPriceMismatch
		}

		return plan, nil
	}

	if subscription == nil ||
		subscription.Items == nil ||
		len(subscription.Items.Data) != 1 {
		return nil, ErrSubscriptionPriceMismatch
	}

	item := subscription.Items.Data[0]

	if item == nil ||
		item.Price == nil ||
		strings.TrimSpace(item.Price.ID) == "" ||
		item.Quantity != 1 {
		return nil, ErrSubscriptionPriceMismatch
	}

	plan, err := s.repo.GetPlanByStripePriceID(
		ctx,
		item.Price.ID,
	)

	if err != nil {
		return nil, err
	}

	if plan == nil || plan.ID == 0 {
		return nil, ErrPlanNotFound
	}

	if err := validateSubscriptionPrice(
		subscription,
		plan.StripePriceID,
	); err != nil {
		return nil, err
	}

	return plan, nil
}
