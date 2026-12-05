package billing

import (
	"context"
	"database/sql"
	"errors"

	"github.com/stripe/stripe-go/v86"
)

type commercialRenewalRecoveryLookup interface {
	FindCommercialReferralRenewalRecovery(
		context.Context, string,
	) (uint, string, error)
}

const commercialRenewalRecoverySQL = `
SELECT user_id, request_id
FROM commercial_referral_payment_authorizations
WHERE stripe_invoice_id = $1
  AND authorization_kind = 'renewal'
  AND status = 'submitted'
`

func (r *SQLRepository) FindCommercialReferralRenewalRecovery(
	ctx context.Context,
	invoiceID string,
) (uint, string, error) {
	if !commercialReferralBillingReleased ||
		r == nil || r.db == nil {
		return 0, "", errCommercialReferralBillingNotReady
	}

	if !validLaunchStripeIdentifier(invoiceID, "in_") {
		return 0, "", ErrWebhookInvalid
	}

	var userID uint
	var requestID string

	err := r.db.QueryRowContext(
		ctx,
		commercialRenewalRecoverySQL,
		invoiceID,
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

func dispatchCommercialRenewalRecovery(
	ctx context.Context,
	enabled bool,
	invoice *stripe.Invoice,
	lookup commercialRenewalRecoveryLookup,
	reconcile func(context.Context, uint, string) error,
) error {
	if !enabled {
		return nil
	}

	if invoice == nil ||
		!validLaunchStripeIdentifier(invoice.ID, "in_") ||
		string(invoice.Status) != "void" {
		return ErrWebhookInvalid
	}

	if lookup == nil || reconcile == nil {
		return errCommercialReferralBillingNotReady
	}

	userID, requestID, err :=
		lookup.FindCommercialReferralRenewalRecovery(
			ctx, invoice.ID,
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

	return reconcile(ctx, userID, requestID)
}

func (s *Service) recoverVoidedCommercialRenewal(
	ctx context.Context,
	invoice *stripe.Invoice,
) error {
	if !commercialReferralBillingReleased {
		return nil
	}

	if s == nil {
		return ErrInvalidInput
	}

	lookup, ok := s.repo.(commercialRenewalRecoveryLookup)
	if !ok {
		return errCommercialReferralBillingNotReady
	}

	return dispatchCommercialRenewalRecovery(
		ctx,
		commercialReferralBillingReleased,
		invoice,
		lookup,
		s.reconcileCommercialReferralRecovery,
	)
}
