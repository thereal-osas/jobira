package billing

import "context"

func dispatchCommercialCheckoutRecovery(
	ctx context.Context,
	enabled bool,
	sessionID string,
	lookup commercialReferralRecoveryLookup,
	reconcile func(context.Context, uint, string) error,
) error {
	if !enabled {
		return nil
	}

	if !validLaunchStripeIdentifier(sessionID, "cs_") {
		return ErrWebhookInvalid
	}

	if lookup == nil || reconcile == nil {
		return errCommercialReferralBillingNotReady
	}

	userID, requestID, err :=
		lookup.FindCommercialReferralCheckoutRecovery(
			ctx, sessionID,
		)

	if err != nil {
		return err
	}

	if userID == 0 && requestID == "" {
		return nil
	}

	if userID == 0 || requestID == "" {
		return ErrWebhookInvalid
	}

	return acknowledgeDeferredCommercialRecovery(reconcile(ctx, userID, requestID))
}

func (s *Service) recoverExpiredCommercialCheckout(
	ctx context.Context,
	sessionID string,
) error {
	if !commercialReferralBillingReleased {
		return nil
	}

	if s == nil {
		return ErrInvalidInput
	}

	lookup, ok := s.repo.(commercialReferralRecoveryLookup)

	if !ok {
		return errCommercialReferralBillingNotReady
	}

	return dispatchCommercialCheckoutRecovery(
		ctx,
		commercialReferralBillingReleased,
		sessionID,
		lookup,
		s.reconcileCommercialReferralRecovery,
	)
}
