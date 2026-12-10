package billing

import (
	"context"
	"database/sql"
	"errors"
	"time"

	"github.com/rodrigueghenda/jobira/internal/domain/referrals"
	"github.com/stripe/stripe-go/v86"
	stripesession "github.com/stripe/stripe-go/v86/checkout/session"
)

type commercialCheckoutRetryReader interface {
	FindCommercialCheckoutRetry(
		context.Context, uint,
	) (string, error)
}

const commercialCheckoutRetrySQL = `
SELECT request_id
FROM commercial_referral_payment_authorizations
WHERE user_id = $1
  AND authorization_kind = 'checkout'
  AND status IN ('reserved', 'coupon_created', 'submitted')
ORDER BY authorized_at DESC
LIMIT 1
`

func (r *SQLRepository) FindCommercialCheckoutRetry(
	ctx context.Context,
	userID uint,
) (string, error) {
	if !commercialReferralBillingReleased ||
		r == nil || r.db == nil {
		return "", errCommercialReferralBillingNotReady
	}

	if userID == 0 {
		return "", ErrInvalidInput
	}

	var requestID string

	err := r.db.QueryRowContext(
		ctx,
		commercialCheckoutRetrySQL,
		userID,
	).Scan(&requestID)

	if errors.Is(err, sql.ErrNoRows) {
		return "", nil
	}

	if err != nil {
		return "", err
	}

	if requestID == "" {
		return "", ErrWebhookInvalid
	}

	return requestID, nil
}

func validateCommercialCheckoutRetry(
	authorization *referrals.CommercialPaymentAuthorization,
	userID uint,
	planID uint,
	customerID string,
	priceID string,
	baseAmountPence int64,
	now time.Time,
) error {
	if authorization == nil ||
		authorization.Kind != "checkout" ||
		authorization.UserID != userID ||
		authorization.PlanID != planID ||
		authorization.CustomerID != customerID ||
		authorization.PriceID != priceID ||
		authorization.BaseAmountPence != baseAmountPence {
		return ErrWebhookInvalid
	}

	return validateCommercialReferralExecution(
		authorization, now,
	)
}

func (s *Service) resumeCommercialCheckout(
	ctx context.Context,
	userID uint,
	planID uint,
	customerID string,
	priceID string,
	baseAmountPence int64,
) (*stripe.CheckoutSession, bool, error) {
	if !commercialReferralBillingReleased {
		return nil, false, nil
	}

	lookup, ok := s.repo.(commercialCheckoutRetryReader)
	if !ok {
		return nil, false, errCommercialReferralBillingNotReady
	}

	requestID, err := lookup.FindCommercialCheckoutRetry(
		ctx, userID,
	)

	if err != nil {
		return nil, false, err
	}

	if requestID == "" {
		return nil, false, nil
	}

	reader, ok := s.repo.(commercialReferralRecoveryReader)
	if !ok {
		return nil, false, errCommercialReferralBillingNotReady
	}

	authorization, err :=
		reader.GetCommercialReferralRecoveryAuthorization(
			ctx, userID, requestID,
		)

	if err != nil {
		return nil, false, err
	}

	if authorization == nil ||
		authorization.RequestID != requestID {
		return nil, false, ErrWebhookInvalid
	}

	if authorization.Kind != "checkout" ||
		authorization.UserID != userID {
		return nil, false, ErrWebhookInvalid
	}

	if commercialCheckoutRecoveryRequired(
		authorization, time.Now().UTC(),
	) {
		if err := s.reconcileCommercialReferralRecovery(
			ctx, userID, requestID,
		); err != nil {
			return nil, false, err
		}

		// Recovery succeeded. The reservation transaction
		// may now determine whether another reward is available.
		return nil, false, nil
	}

	if err := validateCommercialCheckoutRetry(
		authorization,
		userID,
		planID,
		customerID,
		priceID,
		baseAmountPence,
		time.Now().UTC(),
	); err != nil {
		return nil, false, err
	}

	session, err := s.executeCommercialReferralCheckout(
		ctx,
		authorization,
		s.cfg.SuccessURL,
		s.cfg.CancelURL,
	)

	if err != nil {
		return nil, false, err
	}

	if session == nil ||
		session.ID == "" ||
		session.URL == "" {
		return nil, false, ErrCheckoutSessionError
	}

	return session, true, nil
}

func (s *Service) resumeSubmittedCommercialCheckout(
	ctx context.Context,
	authorization *referrals.CommercialPaymentAuthorization,
) (*stripe.CheckoutSession, error) {
	if !commercialReferralBillingReleased {
		return nil, errCommercialReferralBillingNotReady
	}

	if err := validateCommercialReferralExecution(
		authorization, time.Now().UTC(),
	); err != nil {
		return nil, err
	}

	if authorization.Kind != "checkout" ||
		authorization.Status != "submitted" ||
		!validLaunchStripeIdentifier(
			authorization.SessionID, "cs_",
		) {
		return nil, ErrWebhookInvalid
	}

	if err := authorizeCheckoutAccount(
		ctx, s.repo,
		authorization.UserID,
		authorization.PlanID,
	); err != nil {
		return nil, err
	}

	params := &stripe.CheckoutSessionParams{}
	params.Context = ctx

	session, err := stripesession.Get(
		authorization.SessionID, params,
	)

	if err != nil {
		return nil, err
	}

	if session == nil ||
		session.ID != authorization.SessionID ||
		string(session.Status) != "open" ||
		string(session.PaymentStatus) != "unpaid" ||
		session.URL == "" ||
		session.ExpiresAt <= time.Now().UTC().Unix() ||
		session.ExpiresAt > authorization.ExpiresAt.Unix() {
		return nil, ErrWebhookInvalid
	}

	if err := verifyCommercialReferralOpenCheckout(
		session,
		authorization,
		session.ExpiresAt,
	); err != nil {
		return nil, err
	}

	repository, ok :=
		s.repo.(commercialReferralExecutionRepository)

	if !ok {
		return nil, errCommercialReferralBillingNotReady
	}

	if err := repository.SubmitCommercialPaymentAuthorization(
		ctx,
		referrals.CommercialAuthorizationSubmission{
			UserID:    authorization.UserID,
			RequestID: authorization.RequestID,
			CouponID:  authorization.CouponID,
			SessionID: authorization.SessionID,
		},
	); err != nil {
		return nil, err
	}

	return session, nil
}

func commercialCheckoutRecoveryRequired(
	authorization *referrals.CommercialPaymentAuthorization,
	now time.Time,
) bool {
	return authorization != nil &&
		authorization.Kind == "checkout" &&
		authorization.Status == "submitted" &&
		!authorization.ExpiresAt.IsZero() &&
		!now.IsZero() &&
		!now.Before(authorization.ExpiresAt)
}
