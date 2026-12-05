package billing

import (
	"time"

	"github.com/stripe/stripe-go/v86"
)

func authorizeLaunchRenewalFinalization(
	invoice *stripe.Invoice,
	subscription *stripe.Subscription,
	reservation *launchRenewalReservation,
	authorization launchRenewalAuthorization,
	now time.Time,
) (*stripe.InvoiceParams, error) {
	money := authorization.Decision.Authorization

	if invoice == nil ||
		subscription == nil ||
		reservation == nil ||
		now.IsZero() ||
		!authorization.Decision.DiscountRequired ||
		money.DiscountEndsAt == nil ||
		!now.Before(*money.DiscountEndsAt) ||
		reservation.Status != "submitted" ||
		reservation.InvoiceID != invoice.ID ||
		reservation.SubscriptionID != subscription.ID ||
		reservation.SubscriptionID != authorization.SubscriptionID ||
		reservation.CustomerID != authorization.CustomerID ||
		reservation.UserID != authorization.UserID ||
		reservation.PlanID != authorization.PlanID ||
		reservation.PriceID != authorization.PriceID ||
		reservation.CouponID == "" ||
		reservation.BaseAmountPence != money.BaseAmountPence ||
		reservation.DiscountAmountPence != money.DiscountAmountPence ||
		reservation.PayableAmountPence != money.PayableAmountPence ||
		!reservation.DiscountEndsAt.Equal(*money.DiscountEndsAt) ||
		reservation.AuthorizedAt.IsZero() ||
		reservation.AuthorizedAt.Before(reservation.DiscountStartsAt) ||
		!reservation.AuthorizedAt.Before(reservation.DiscountEndsAt) ||
		now.Before(reservation.AuthorizedAt) {
		return nil, ErrWebhookInvalid
	}

	requestID, err := launchRenewalRequestID(invoice.ID)

	if err != nil ||
		requestID != reservation.RequestID {
		return nil, ErrWebhookInvalid
	}

	if err := verifyLaunchRenewalUpdatedInvoice(
		invoice,
		reservation.InvoiceID,
		reservation.CouponID,
		reservation.RequestID,
		authorization,
	); err != nil {
		return nil, err
	}

	if err := verifyLaunchRenewalLine(
		invoice,
		subscription,
		authorization,
	); err != nil {
		return nil, err
	}

	item := subscription.Items.Data[0]
	line := invoice.Lines.Data[0]

	if line.Period == nil {
		return nil, ErrWebhookInvalid
	}

	if err := verifyLaunchRenewalBillingPeriod(
		item.CurrentPeriodStart,
		item.CurrentPeriodEnd,
		line.Period.Start,
		line.Period.End,
	); err != nil {
		return nil, err
	}

	invoiceAt := time.Unix(invoice.Created, 0).UTC()

	if invoice.Created <= 0 ||
		invoiceAt.Before(reservation.DiscountStartsAt) ||
		!invoiceAt.Before(reservation.DiscountEndsAt) ||
		invoiceAt.After(now) {
		return nil, ErrWebhookInvalid
	}

	params := &stripe.InvoiceParams{
		AutoAdvance: stripe.Bool(true),
	}

	params.SetIdempotencyKey(
		"jobira-renewal-release-" + requestID,
	)

	return params, nil
}

func verifyLaunchRenewalBillingPeriod(
	subscriptionStart int64,
	subscriptionEnd int64,
	invoiceStart int64,
	invoiceEnd int64,
) error {
	if subscriptionStart <= 0 ||
		subscriptionEnd <= subscriptionStart ||
		invoiceStart <= 0 ||
		invoiceEnd <= invoiceStart ||
		subscriptionStart != invoiceStart ||
		subscriptionEnd != invoiceEnd {
		return ErrWebhookInvalid
	}

	return nil
}
