package billing

import (
	"context"
	"database/sql"
	"errors"

	"github.com/rodrigueghenda/jobira/internal/domain/referrals"
)

type commercialReferralRecoveryReader interface {
	GetCommercialReferralRecoveryAuthorization(
		context.Context,
		uint,
		string,
	) (*referrals.CommercialPaymentAuthorization, error)
}

var _ commercialReferralRecoveryReader = (*SQLRepository)(nil)

const commercialReferralRecoverySelect = `
SELECT
    request_id,
    reward_id,
    user_id,
    plan_id,
    authorization_kind,
    stripe_customer_id,
    stripe_price_id,
    stripe_product_id,
    COALESCE(stripe_subscription_id,''),
    COALESCE(stripe_invoice_id,''),
    COALESCE(stripe_coupon_id,''),
    COALESCE(stripe_session_id,''),
    base_amount_pence,
    discount_amount_pence,
    payable_amount_pence,
    authorized_at,
    authorization_expires_at,
    status
FROM commercial_referral_payment_authorizations
WHERE request_id = $1
  AND user_id = $2
  AND status IN (
      'reserved',
      'coupon_created',
      'submitted',
      'expired'
  )
`

func (r *SQLRepository) GetCommercialReferralRecoveryAuthorization(
	ctx context.Context,
	userID uint,
	requestID string,
) (*referrals.CommercialPaymentAuthorization, error) {
	if !commercialReferralBillingReleased {
		return nil, errCommercialReferralBillingNotReady
	}

	if r == nil || r.db == nil {
		return nil, errCommercialReferralBillingNotReady
	}

	if userID == 0 || requestID == "" {
		return nil, ErrWebhookInvalid
	}

	var result referrals.CommercialPaymentAuthorization

	err := r.db.QueryRowContext(
		ctx,
		commercialReferralRecoverySelect,
		requestID,
		userID,
	).Scan(
		&result.RequestID,
		&result.RewardID,
		&result.UserID,
		&result.PlanID,
		&result.Kind,
		&result.CustomerID,
		&result.PriceID,
		&result.ProductID,
		&result.SubscriptionID,
		&result.InvoiceID,
		&result.CouponID,
		&result.SessionID,
		&result.BaseAmountPence,
		&result.DiscountAmountPence,
		&result.PayableAmountPence,
		&result.AuthorizedAt,
		&result.ExpiresAt,
		&result.Status,
	)

	if errors.Is(err, sql.ErrNoRows) {
		return nil, ErrWebhookInvalid
	}

	if err != nil {
		return nil, err
	}

	if result.UserID != userID ||
		result.RequestID != requestID ||
		result.RewardID == 0 {
		return nil, ErrWebhookInvalid
	}

	return &result, nil
}
