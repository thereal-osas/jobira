package billing

import (
	"context"
	"errors"
	"time"

	"github.com/stripe/stripe-go/v86"
	stripeinvoice "github.com/stripe/stripe-go/v86/invoice"
)

func launchRenewalEventEligible(
	invoice *stripe.Invoice,
) bool {
	return invoice != nil &&
		string(invoice.BillingReason) == "subscription_cycle"
}

func launchRenewalEventIdentity(
	invoice *stripe.Invoice,
) (string, string, error) {
	if invoice == nil ||
		!validLaunchStripeIdentifier(invoice.ID, "in_") ||
		invoice.Customer == nil ||
		!validLaunchStripeIdentifier(invoice.Customer.ID, "cus_") ||
		invoice.Parent == nil ||
		invoice.Parent.SubscriptionDetails == nil ||
		invoice.Parent.SubscriptionDetails.Subscription == nil ||
		!validLaunchStripeIdentifier(
			invoice.Parent.SubscriptionDetails.Subscription.ID,
			"sub_",
		) ||
		invoice.Created <= 0 {
		return "", "", ErrWebhookInvalid
	}

	return invoice.Customer.ID,
		invoice.Parent.SubscriptionDetails.Subscription.ID,
		nil
}

func (s *Service) handleLaunchRenewalInvoiceCreated(
	ctx context.Context,
	eventInvoice *stripe.Invoice,
) error {
	// Preserve existing billing until the entire promotional
	// payment lifecycle is ready for release.
	if !launchDiscountCheckoutReleased {
		return nil
	}

	if !launchRenewalEventEligible(eventInvoice) {
		return nil
	}

	customerID, subscriptionID, err :=
		launchRenewalEventIdentity(eventInvoice)

	if err != nil {
		return err
	}

	reader, ok := s.repo.(launchRenewalAuthorizationReader)
	if !ok {
		return ErrLaunchDiscountNotReady
	}

	authorization, err := reader.GetLaunchRenewalAuthorization(
		ctx,
		customerID,
		subscriptionID,
		time.Unix(eventInvoice.Created, 0).UTC(),
	)

	if errors.Is(err, ErrSubscriptionNotFound) {
		// No matching commercial subscription.
		return nil
	}

	if err != nil {
		return err
	}

	if authorization.CustomerID != customerID ||
		authorization.SubscriptionID != subscriptionID {
		return ErrWebhookInvalid
	}

	if !authorization.Decision.DiscountRequired {
		return nil
	}

	params := &stripe.InvoiceParams{}
	params.Context = ctx
	params.AddExpand("discounts")

	invoice, err := stripeinvoice.Get(
		eventInvoice.ID,
		params,
	)
	if err != nil {
		return err
	}

	freshCustomerID, freshSubscriptionID, err :=
		launchRenewalEventIdentity(invoice)

	if err != nil {
		return err
	}

	if invoice.ID != eventInvoice.ID ||
		freshCustomerID != customerID ||
		freshSubscriptionID != subscriptionID ||
		invoice.Created != eventInvoice.Created ||
		!launchRenewalEventEligible(invoice) {
		return ErrWebhookInvalid
	}

	if string(invoice.Status) != "draft" {
		// A discounted renewal must not be silently accepted
		// after finalization at an unverified amount.
		return ErrLaunchDiscountNotReady
	}

	subscription, err := s.subscriptionRetriever.Get(
		subscriptionID,
	)
	if err != nil {
		return err
	}

	return s.executeLaunchRenewalInvoice(
		ctx,
		invoice,
		subscription,
		authorization,
	)
}
