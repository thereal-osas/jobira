package billing

import (
	"context"
	"regexp"
	"time"
)

var checkoutPurchasePricePattern = regexp.MustCompile(
	`^price_[A-Za-z0-9_]+$`,
)

func validCheckoutPurchasePrice(priceID string) bool {
	return len(priceID) <= 255 &&
		checkoutPurchasePricePattern.MatchString(priceID)
}

func (r *SQLRepository) saveCheckoutPurchaseEvidence(
	ctx context.Context,
	record *CheckoutSessionRecord,
) error {
	if record == nil ||
		record.UserID == 0 ||
		record.PlanID == 0 ||
		record.StripeSessionID == "" ||
		record.StripeCustomerID == "" ||
		record.StripeSubscriptionID != "" ||
		record.Status != "created" ||
		!validCheckoutPurchasePrice(record.PurchaseStripePriceID) {
		return ErrInvalidInput
	}

	if err := ctx.Err(); err != nil {
		return err
	}

	const query = `
        INSERT INTO billing_checkout_sessions (
            user_id,
            plan_id,
            stripe_session_id,
            stripe_customer_id,
            stripe_subscription_id,
            status,
            purchase_stripe_price_id,
            created_at,
            updated_at
        )
        VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $8)
        RETURNING id, created_at, updated_at
    `

	return r.db.QueryRowContext(
		ctx,
		query,
		record.UserID,
		record.PlanID,
		record.StripeSessionID,
		record.StripeCustomerID,
		record.StripeSubscriptionID,
		record.Status,
		record.PurchaseStripePriceID,
		time.Now().UTC(),
	).Scan(
		&record.ID,
		&record.CreatedAt,
		&record.UpdatedAt,
	)
}
