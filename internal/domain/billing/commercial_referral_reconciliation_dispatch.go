package billing

import (
	"context"
	"log"

	"github.com/stripe/stripe-go/v86"
)

func dispatchCommercialReconciliation(
	ctx context.Context,
	enabled bool,
	eventType string,
	process func(context.Context) error,
	reconcile func(context.Context) error,
) error {
	if process == nil {
		return ErrWebhookInvalid
	}

	if err := process(ctx); err != nil {
		return err
	}

	if !enabled {
		return nil
	}

	switch eventType {
	case "invoice.paid",
		"invoice.voided",
		"checkout.session.expired",
		"charge.refunded",
		"charge.dispute.closed":
	default:
		return nil
	}

	if reconcile == nil {
		return ErrWebhookInvalid
	}

	return reconcile(ctx)
}

func (s *Service) handleVerifiedWebhookEvent(
	ctx context.Context,
	event stripe.Event,
) error {
	return dispatchCommercialReconciliation(
		ctx,
		commercialReferralBillingReleased,
		string(event.Type),
		func(ctx context.Context) error {
			return s.handleVerifiedWebhookEventCore(ctx, event)
		},
		func(ctx context.Context) error {
			err := s.reconcileRevokedCommercialReservations(ctx)

			if err != nil {
				log.Print("Commercial reservation reconciliation failed")
			}

			return err
		},
	)
}
