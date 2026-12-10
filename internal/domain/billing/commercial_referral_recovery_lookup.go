package billing

import (
	"context"
	"database/sql"
	"errors"
)

type commercialReferralRecoveryLookup interface {
	FindCommercialReferralCheckoutRecovery(
		context.Context, string,
	) (uint, string, error)
}

var _ commercialReferralRecoveryLookup = (*SQLRepository)(nil)

const commercialReferralCheckoutRecoverySQL = `
SELECT user_id, request_id
FROM commercial_referral_payment_authorizations
WHERE stripe_session_id = $1
  AND authorization_kind = 'checkout'
  AND status = 'submitted'
`

func (r *SQLRepository) FindCommercialReferralCheckoutRecovery(
	ctx context.Context,
	sessionID string,
) (uint, string, error) {
	if !commercialReferralBillingReleased {
		return 0, "", errCommercialReferralBillingNotReady
	}

	if r == nil || r.db == nil {
		return 0, "", errCommercialReferralBillingNotReady
	}

	if !validLaunchStripeIdentifier(sessionID, "cs_") {
		return 0, "", ErrWebhookInvalid
	}

	var userID uint
	var requestID string

	err := r.db.QueryRowContext(
		ctx,
		commercialReferralCheckoutRecoverySQL,
		sessionID,
	).Scan(&userID, &requestID)

	if errors.Is(err, sql.ErrNoRows) {
		return 0, "", nil
	}

	if err != nil {
		return 0, "", err
	}

	if userID == 0 || requestID == "" {
		return 0, "", ErrWebhookInvalid
	}

	return userID, requestID, nil
}
