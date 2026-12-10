package billing

import (
	"context"

	"github.com/rodrigueghenda/jobira/internal/domain/referrals"
)

type commercialReferralReversalRepository interface {
	ReverseCommercialReferralPayment(
		context.Context,
		referrals.CommercialPaymentReversalEvidence,
	) (referrals.CommercialPaymentReversalResult, error)
}

var _ commercialReferralReversalRepository = (*SQLRepository)(nil)

func (r *SQLRepository) ReverseCommercialReferralPayment(
	ctx context.Context,
	evidence referrals.CommercialPaymentReversalEvidence,
) (referrals.CommercialPaymentReversalResult, error) {
	if !commercialReferralBillingReleased {
		return referrals.CommercialPaymentReversalResult{},
			errCommercialReferralBillingNotReady
	}

	if r == nil || r.db == nil {
		return referrals.CommercialPaymentReversalResult{},
			errCommercialReferralBillingNotReady
	}

	return referrals.NewSQLRepository(r.db).
		ReverseCommercialPayment(ctx, evidence)
}

func dispatchCommercialReferralReversal(
	ctx context.Context,
	enabled bool,
	repository commercialReferralReversalRepository,
	evidence referrals.CommercialPaymentReversalEvidence,
) error {
	if !enabled {
		return nil
	}

	if !evidence.StripeVerified {
		return ErrWebhookInvalid
	}

	if !evidence.FullyRefunded && !evidence.DisputeLost {
		return nil
	}

	if !validLaunchStripeIdentifier(evidence.InvoiceID, "in_") ||
		!validLaunchStripeIdentifier(evidence.CustomerID, "cus_") ||
		!validLaunchStripeIdentifier(evidence.SubscriptionID, "sub_") {
		return ErrWebhookInvalid
	}

	if repository == nil {
		return errCommercialReferralBillingNotReady
	}

	_, err := repository.ReverseCommercialReferralPayment(
		ctx, evidence,
	)

	return err
}

func (s *Service) processCommercialReferralReversal(
	ctx context.Context,
	evidence referrals.CommercialPaymentReversalEvidence,
) error {
	if !commercialReferralBillingReleased {
		return nil
	}

	if s == nil {
		return errCommercialReferralBillingNotReady
	}

	repository, ok :=
		s.repo.(commercialReferralReversalRepository)

	if !ok {
		return errCommercialReferralBillingNotReady
	}

	return dispatchCommercialReferralReversal(
		ctx,
		commercialReferralBillingReleased,
		repository,
		evidence,
	)
}
