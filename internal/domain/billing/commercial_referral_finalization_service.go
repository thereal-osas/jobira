package billing

import (
	"context"
	"time"

	"github.com/rodrigueghenda/jobira/internal/domain/referrals"
	"github.com/stripe/stripe-go/v86"
	stripeinvoice "github.com/stripe/stripe-go/v86/invoice"
	stripesubscription "github.com/stripe/stripe-go/v86/subscription"
)

func verifyCommercialReferralFinalizationBinding(
	expected *referrals.CommercialPaymentAuthorization,
	persisted *referrals.CommercialPaymentAuthorization,
) error {
	if expected == nil ||
		persisted == nil ||
		persisted.Status != "submitted" ||
		persisted.Kind != "renewal" ||
		expected.Kind != persisted.Kind ||
		expected.RequestID != persisted.RequestID ||
		expected.UserID != persisted.UserID ||
		expected.RewardID != persisted.RewardID ||
		expected.PlanID != persisted.PlanID ||
		expected.CustomerID != persisted.CustomerID ||
		expected.SubscriptionID != persisted.SubscriptionID ||
		expected.InvoiceID != persisted.InvoiceID ||
		expected.PriceID != persisted.PriceID ||
		expected.ProductID != persisted.ProductID ||
		expected.CouponID != persisted.CouponID ||
		expected.SessionID != persisted.SessionID ||
		expected.BaseAmountPence != persisted.BaseAmountPence ||
		expected.DiscountAmountPence != persisted.DiscountAmountPence ||
		expected.PayableAmountPence != persisted.PayableAmountPence ||
		!expected.AuthorizedAt.Equal(persisted.AuthorizedAt) ||
		!expected.ExpiresAt.Equal(persisted.ExpiresAt) {
		return ErrWebhookInvalid
	}

	return nil
}

func (s *Service) finalizeCommercialReferralRenewal(
	ctx context.Context,
	expected *referrals.CommercialPaymentAuthorization,
) error {
	if !commercialReferralBillingReleased {
		return errCommercialReferralBillingNotReady
	}

	if s == nil || expected == nil {
		return ErrInvalidInput
	}

	reader, ok := s.repo.(commercialReferralRecoveryReader)

	if !ok {
		return errCommercialReferralBillingNotReady
	}

	persisted, err := reader.GetCommercialReferralRecoveryAuthorization(
		ctx, expected.UserID, expected.RequestID,
	)

	if err != nil {
		return err
	}

	if err := verifyCommercialReferralFinalizationBinding(
		expected, persisted,
	); err != nil {
		return err
	}

	if err := validateCommercialReferralExecution(
		persisted, time.Now().UTC(),
	); err != nil {
		return err
	}

	invoiceParams := &stripe.InvoiceParams{}
	invoiceParams.Context = ctx
	invoiceParams.AddExpand("discounts")

	invoice, err := stripeinvoice.Get(
		persisted.InvoiceID, invoiceParams,
	)

	if err != nil {
		return err
	}

	subscriptionParams := &stripe.SubscriptionParams{}
	subscriptionParams.Context = ctx

	subscription, err := stripesubscription.Get(
		persisted.SubscriptionID, subscriptionParams,
	)

	if err != nil {
		return err
	}

	if invoice == nil || subscription == nil {
		return ErrWebhookInvalid
	}

	// A previously released draft must not trigger another
	// collection update.
	if invoice.AutoAdvance {
		comparable := *invoice
		comparable.AutoAdvance = false

		_, err := authorizeCommercialReferralRenewalFinalization(
			&comparable,
			subscription,
			persisted,
			time.Now().UTC(),
		)

		return err
	}

	params, err := authorizeCommercialReferralRenewalFinalization(
		invoice,
		subscription,
		persisted,
		time.Now().UTC(),
	)

	if err != nil {
		return err
	}

	params.Context = ctx
	params.AddExpand("discounts")

	repository, ok := s.repo.(commercialReferralExecutionRepository)
	if !ok {
		return errCommercialReferralBillingNotReady
	}

	if err := repository.SubmitCommercialPaymentAuthorization(
		ctx,
		referrals.CommercialAuthorizationSubmission{
			UserID:         persisted.UserID,
			RequestID:      persisted.RequestID,
			CouponID:       persisted.CouponID,
			SubscriptionID: persisted.SubscriptionID,
			InvoiceID:      persisted.InvoiceID,
		},
	); err != nil {
		return err
	}

	if err := validateCommercialReferralExecution(
		persisted, time.Now().UTC(),
	); err != nil {
		return err
	}

	released, err := stripeinvoice.Update(
		persisted.InvoiceID, params,
	)

	if err != nil {
		return err
	}

	if released == nil ||
		released.ID != persisted.InvoiceID ||
		!released.AutoAdvance {
		return ErrWebhookInvalid
	}

	comparable := *released
	comparable.AutoAdvance = false

	if err := verifyCommercialReferralHeldRenewal(
		&comparable, persisted,
	); err != nil {
		return err
	}

	// Subscription access remains controlled by the
	// independently verified paid-invoice webhook.
	return nil
}
