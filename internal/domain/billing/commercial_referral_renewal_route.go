package billing

import (
	"context"
	"time"

	"github.com/rodrigueghenda/jobira/internal/domain/referrals"
	"github.com/stripe/stripe-go/v86"
	stripeinvoice "github.com/stripe/stripe-go/v86/invoice"
	stripesubscription "github.com/stripe/stripe-go/v86/subscription"
)

func (s *Service) handleCommercialRenewalInvoiceCreated(
	ctx context.Context,
	eventInvoice *stripe.Invoice,
) error {
	if !commercialReferralBillingReleased {
		return nil
	}

	if eventInvoice == nil {
		return ErrWebhookInvalid
	}

	if string(eventInvoice.BillingReason) != "subscription_cycle" {
		return nil
	}

	if !validLaunchStripeIdentifier(eventInvoice.ID, "in_") {
		return ErrWebhookInvalid
	}

	params := &stripe.InvoiceParams{}
	params.Context = ctx
	params.AddExpand("discounts")

	invoice, err := stripeinvoice.Get(
		eventInvoice.ID, params,
	)
	if err != nil {
		return err
	}

	if invoice == nil ||
		invoice.ID != eventInvoice.ID ||
		invoice.Customer == nil ||
		invoice.Parent == nil ||
		invoice.Parent.SubscriptionDetails == nil ||
		invoice.Parent.SubscriptionDetails.Subscription == nil ||
		invoice.Created <= 0 {
		return ErrWebhookInvalid
	}

	customerID := invoice.Customer.ID
	subscriptionID :=
		invoice.Parent.SubscriptionDetails.Subscription.ID

	reader, ok := s.repo.(launchRenewalAuthorizationReader)
	if !ok {
		return errCommercialReferralBillingNotReady
	}

	launch, err := reader.GetLaunchRenewalAuthorization(
		ctx,
		customerID,
		subscriptionID,
		time.Unix(invoice.Created, 0).UTC(),
	)
	if err != nil {
		return err
	}

	// Launch discounts always take precedence.
	if launch.Decision.DiscountRequired {
		return nil
	}

	if launch.UserID == 0 ||
		launch.PlanID == 0 ||
		launch.CustomerID != customerID ||
		launch.SubscriptionID != subscriptionID {
		return ErrWebhookInvalid
	}

	baseAmount :=
		launch.Decision.Authorization.BaseAmountPence

	eligibility, ok :=
		s.repo.(commercialCheckoutEligibilityReader)

	if !ok {
		return errCommercialReferralBillingNotReady
	}

	eligible, err := eligibility.CommercialCheckoutEligible(
		ctx,
		launch.UserID,
		launch.PlanID,
		customerID,
		launch.PriceID,
		baseAmount,
	)

	if err != nil || !eligible {
		return err
	}

	if string(invoice.Status) != "draft" {
		return nil
	}

	repository, ok :=
		s.repo.(commercialReferralExecutionRepository)

	if !ok {
		return errCommercialReferralBillingNotReady
	}

	subscriptionParams := &stripe.SubscriptionParams{}
	subscriptionParams.Context = ctx

	subscription, err := stripesubscription.Get(
		subscriptionID, subscriptionParams,
	)

	if err != nil {
		return err
	}

	if err := verifyLaunchRenewalLine(
		invoice, subscription, launch,
	); err != nil {
		return err
	}

	productID, err := retrieveCommercialStripePrice(
		launch.PriceID,
		baseAmount,
		"monthly",
	)

	if err != nil {
		return err
	}

	requestID := "ref-renewal-" + invoice.ID

	authorization, err :=
		repository.ReserveCommercialPaymentAuthorization(
			ctx,
			referrals.CommercialAuthorizationRequest{
				UserID:          launch.UserID,
				PlanID:          launch.PlanID,
				RequestID:       requestID,
				Kind:            "renewal",
				CustomerID:      customerID,
				PriceID:         launch.PriceID,
				ProductID:       productID,
				SubscriptionID:  subscriptionID,
				InvoiceID:       invoice.ID,
				BaseAmountPence: baseAmount,
				ExpiresAt:       time.Unix(invoice.Created, 0).UTC().Add(2 * time.Hour),
			},
		)

	selection, err :=
		resolveCommercialReservationSelection(
			authorization, err,
		)

	if err != nil {
		return err
	}

	if selection == commercialPaymentOrdinary {
		return nil
	}

	return s.executeCommercialReferralRenewal(
		ctx,
		invoice,
		subscription,
		authorization,
	)
}
