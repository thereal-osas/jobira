package billing

import (
	"context"
	"errors"
	"strings"

	"github.com/stripe/stripe-go/v86"
)

type companySeatBillingPlan struct {
	PlanID          uint
	Family          string
	Tier            string
	Interval        string
	BasePriceID     string
	SeatPriceID     string
	SeatAmountPence int
	SeatCurrency    string
	SeatPriceActive bool
}

type resolvedCompanySeatItems struct {
	PlanID      uint
	Interval    string
	BasePriceID string
	SeatPriceID string
	SeatItemID  string
	Quantity    int64
}

type companySeatPlanLookup func(
	context.Context,
	string,
) (*companySeatBillingPlan, error)

func resolveCompanySeatSubscription(
	ctx context.Context,
	subscription *stripe.Subscription,
	lookup companySeatPlanLookup,
) (*resolvedCompanySeatItems, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}

	if subscription == nil ||
		subscription.Items == nil ||
		subscription.Items.HasMore ||
		lookup == nil ||
		strings.TrimSpace(subscription.ID) == "" {
		return nil, ErrInvalidCompanySeatItems
	}

	items := subscription.Items.Data

	if len(items) == 0 || len(items) > 2 {
		return nil, ErrInvalidCompanySeatItems
	}

	var plan *companySeatBillingPlan

	for _, item := range items {
		if item == nil ||
			item.Price == nil ||
			strings.TrimSpace(item.Price.ID) == "" {
			return nil, ErrInvalidCompanySeatItems
		}

		candidate, err := lookup(ctx, item.Price.ID)

		if errors.Is(err, ErrPlanNotFound) {
			continue
		}

		if err != nil {
			return nil, err
		}

		if candidate == nil ||
			candidate.PlanID == 0 ||
			candidate.BasePriceID != item.Price.ID ||
			plan != nil {
			return nil, ErrInvalidCompanySeatItems
		}

		plan = candidate
	}

	if plan == nil {
		return nil, ErrPlanNotFound
	}

	result := &resolvedCompanySeatItems{
		PlanID:      plan.PlanID,
		Interval:    plan.Interval,
		BasePriceID: plan.BasePriceID,
	}

	if len(items) == 1 {
		if err := validateSubscriptionPrice(
			subscription, plan.BasePriceID,
		); err != nil {
			return nil, err
		}

		return result, nil
	}

	if plan.Family != "company" ||
		(plan.Tier != "standard" && plan.Tier != "premium") ||
		!plan.SeatPriceActive ||
		strings.TrimSpace(plan.SeatPriceID) == "" ||
		plan.SeatCurrency != "gbp" {
		return nil, ErrInvalidCompanySeatItems
	}

	expectedAmount, valid := companySeatPricePence(
		plan.Interval,
	)

	if !valid || plan.SeatAmountPence != expectedAmount {
		return nil, ErrInvalidCompanySeatItems
	}

	quantity, err := validateCompanySeatItems(
		subscription,
		plan.Family,
		plan.Interval,
		plan.BasePriceID,
		plan.SeatPriceID,
	)

	if err != nil {
		return nil, err
	}

	if quantity <= 0 {
		return nil, ErrInvalidCompanySeatItems
	}

	result.Quantity = quantity
	result.SeatPriceID = plan.SeatPriceID

	for _, item := range items {
		if item.Price.ID == plan.SeatPriceID {
			result.SeatItemID = item.ID
		}
	}

	if result.SeatItemID == "" {
		return nil, ErrInvalidCompanySeatItems
	}

	return result, nil
}
