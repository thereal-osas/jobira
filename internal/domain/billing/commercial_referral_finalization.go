package billing

import (
	"time"

	"github.com/rodrigueghenda/jobira/internal/domain/referrals"
	"github.com/stripe/stripe-go/v86"
)

func authorizeCommercialReferralRenewalFinalization(
	invoice *stripe.Invoice,
	subscription *stripe.Subscription,
	authorization *referrals.CommercialPaymentAuthorization,
	now time.Time,
) (*stripe.InvoiceParams, error) {
	if err := validateCommercialReferralExecution(
		authorization, now,
	); err != nil {
		return nil, err
	}

	if invoice == nil ||
		subscription == nil ||
		authorization.Kind != "renewal" ||
		authorization.Status != "submitted" ||
		invoice.AutoAdvance ||
		invoice.ID != authorization.InvoiceID ||
		subscription.ID != authorization.SubscriptionID ||
		invoice.Created <= 0 {
		return nil, ErrWebhookInvalid
	}

	invoiceAt := time.Unix(invoice.Created, 0).UTC()

	if invoiceAt.After(now) ||
		!invoiceAt.Before(authorization.ExpiresAt) {
		return nil, ErrWebhookInvalid
	}

	if err := verifyCommercialReferralHeldRenewal(
		invoice, authorization,
	); err != nil {
		return nil, err
	}

	var lineAuthorization launchRenewalAuthorization

	lineAuthorization.CustomerID = authorization.CustomerID
	lineAuthorization.SubscriptionID = authorization.SubscriptionID
	lineAuthorization.PriceID = authorization.PriceID

	if err := verifyLaunchRenewalLine(
		invoice, subscription, lineAuthorization,
	); err != nil {
		return nil, err
	}

	if subscription.Items == nil ||
		len(subscription.Items.Data) != 1 ||
		subscription.Items.Data[0] == nil ||
		invoice.Lines == nil ||
		len(invoice.Lines.Data) != 1 ||
		invoice.Lines.Data[0] == nil ||
		invoice.Lines.Data[0].Period == nil {
		return nil, ErrWebhookInvalid
	}

	item := subscription.Items.Data[0]
	line := invoice.Lines.Data[0]

	if err := verifyLaunchRenewalBillingPeriod(
		item.CurrentPeriodStart,
		item.CurrentPeriodEnd,
		line.Period.Start,
		line.Period.End,
	); err != nil {
		return nil, err
	}

	params := &stripe.InvoiceParams{
		AutoAdvance: stripe.Bool(true),
	}

	params.SetIdempotencyKey(
		"jobira-referral-release-" + authorization.RequestID,
	)

	return params, nil
}
