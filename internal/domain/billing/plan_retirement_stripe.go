package billing

import (
	"context"
	"errors"
	"strings"
	"time"

	"github.com/stripe/stripe-go/v86"
)

var errPlanRetirementMutation = errors.New(
	"stripe plan retirement mutation failed",
)

type retirementSubscriptionUpdater interface {
	Update(
		string,
		*stripe.SubscriptionParams,
	) (*stripe.Subscription, error)
}

func schedulePlanRetirement(
	ctx context.Context,
	updater retirementSubscriptionUpdater,
	subscriptionID string,
	periodEnd time.Time,
	existingCancellation *time.Time,
	now time.Time,
) error {
	if updater == nil ||
		strings.TrimSpace(subscriptionID) != subscriptionID ||
		!strings.HasPrefix(subscriptionID, "sub_") ||
		len(subscriptionID) <= 4 {
		return errPlanRetirementMutation
	}

	if err := ctx.Err(); err != nil {
		return err
	}

	deadline, err := planRetirementDeadline(
		periodEnd,
		existingCancellation,
		now,
	)
	if err != nil {
		return err
	}

	if deadline.Unix() <= now.Unix() {
		return errUnsafePlanRetirementDeadline
	}

	params := &stripe.SubscriptionParams{
		CancelAt:          stripe.Int64(deadline.Unix()),
		ProrationBehavior: stripe.String("none"),
	}

	params.Context = ctx

	result, err := updater.Update(subscriptionID, params)
	if err != nil {
		return err
	}

	if result == nil ||
		result.ID != subscriptionID ||
		result.CancelAt != deadline.Unix() {
		return errPlanRetirementMutation
	}

	return nil
}
