package billing

import (
	"context"
	"database/sql"
	"errors"

	"github.com/stripe/stripe-go/v86"
)

type checkoutPurchaseEvidenceReader interface {
	GetCheckoutPurchasePrice(
		context.Context, *CheckoutSessionRecord,
	) (string, error)
}

func (r *SQLRepository) GetCheckoutPurchasePrice(
	ctx context.Context,
	record *CheckoutSessionRecord,
) (string, error) {
	if record == nil ||
		record.UserID == 0 ||
		record.PlanID == 0 ||
		record.StripeSessionID == "" {
		return "", ErrInvalidInput
	}

	const query = `
        SELECT COALESCE(purchase_stripe_price_id, '')
        FROM billing_checkout_sessions
        WHERE stripe_session_id = $1
          AND user_id = $2
          AND plan_id = $3
          AND COALESCE(stripe_customer_id, '') = $4
    `

	var price string

	err := r.db.QueryRowContext(
		ctx,
		query,
		record.StripeSessionID,
		record.UserID,
		record.PlanID,
		record.StripeCustomerID,
	).Scan(&price)

	if errors.Is(err, sql.ErrNoRows) {
		return "", ErrCheckoutSessionNotFound
	}

	if err != nil {
		return "", err
	}

	return price, nil
}

func (s *Service) verifyCheckoutPurchaseEvidence(
	ctx context.Context,
	record *CheckoutSessionRecord,
	subscription *stripe.Subscription,
) error {
	if record == nil ||
		record.UserID == 0 ||
		record.PlanID == 0 ||
		record.StripeSessionID == "" ||
		subscription == nil {
		return ErrWebhookInvalid
	}

	if err := ctx.Err(); err != nil {
		return err
	}

	switch subscription.Status {
	case stripe.SubscriptionStatusCanceled,
		stripe.SubscriptionStatusActive,
		stripe.SubscriptionStatusTrialing:
	default:
		return ErrWebhookInvalid
	}

	price := record.PurchaseStripePriceID

	if reader, ok := s.repo.(checkoutPurchaseEvidenceReader); ok {
		storedPrice, err := reader.GetCheckoutPurchasePrice(ctx, record)
		if err != nil {
			return err
		}

		if price != "" && price != storedPrice {
			return ErrSubscriptionPriceMismatch
		}

		price = storedPrice
	}

	// Legacy records have no immutable purchase evidence.
	// Retain existing verification without claiming a historical snapshot.
	if price == "" {
		if subscription.Status == stripe.SubscriptionStatusCanceled {
			return s.verifyHistoricalSubscriptionPrice(
				ctx, record.PlanID, subscription,
			)
		}

		return s.verifyPurchasedSubscriptionPrice(
			ctx, record.PlanID, subscription,
		)
	}

	if !validCheckoutPurchasePrice(price) {
		return ErrWebhookInvalid
	}

	if err := validateSubscriptionPrice(subscription, price); err != nil {
		return err
	}

	// Historical evidence never authorises a new purchase of
	// a disabled plan.
	if subscription.Status != stripe.SubscriptionStatusCanceled {
		plan, err := s.repo.GetPlanByID(ctx, record.PlanID)
		if err != nil {
			return err
		}

		if plan == nil || plan.ID != record.PlanID {
			return ErrPlanNotFound
		}
	}

	return ctx.Err()
}
