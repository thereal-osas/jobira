package billing

import (
	"context"

	"github.com/stripe/stripe-go/v86"
	stripeinvoice "github.com/stripe/stripe-go/v86/invoice"
)

func buildLaunchPaidCheckoutRequest(
	session *stripe.CheckoutSession,
	details launchStripeInvoiceDetails,
) (launchPaidCheckoutRequest, error) {
	var request launchPaidCheckoutRequest

	if session == nil ||
		session.Customer == nil ||
		session.Subscription == nil ||
		session.Invoice == nil ||
		string(session.Mode) != "subscription" ||
		string(session.Status) != "complete" ||
		string(session.PaymentStatus) != "paid" ||
		string(session.Currency) != "gbp" ||
		session.Customer.ID != details.CustomerID ||
		session.Subscription.ID != details.SubscriptionID ||
		session.Invoice.ID != details.InvoiceID ||
		session.Metadata["launch_request_id"] == "" ||
		session.AmountSubtotal != details.BaseAmountPence ||
		session.AmountTotal != details.PayableAmountPence ||
		session.TotalDetails == nil ||
		session.TotalDetails.AmountDiscount != details.DiscountAmountPence ||
		session.TotalDetails.AmountTax != 0 {
		return request, ErrWebhookInvalid
	}

	userID, err := metadataUint(
		session.Metadata, "user_id",
	)
	if err != nil {
		return request, err
	}

	planID, err := metadataUint(
		session.Metadata, "plan_id",
	)
	if err != nil {
		return request, err
	}

	request = launchPaidCheckoutRequest{
		SessionID:   session.ID,
		UserID:      userID,
		PlanID:      planID,
		PeriodStart: details.PeriodStart,
		PeriodEnd:   details.PeriodEnd,
		Evidence: launchPaidInvoiceEvidence{
			RequestID:        session.Metadata["launch_request_id"],
			CustomerID:       details.CustomerID,
			SubscriptionID:   details.SubscriptionID,
			InvoiceID:        details.InvoiceID,
			PriceID:          details.PriceID,
			CouponID:         details.CouponID,
			Currency:         "gbp",
			Paid:             true,
			CompleteLines:    true,
			Quantity:         1,
			SubtotalPence:    details.BaseAmountPence,
			DiscountPence:    details.DiscountAmountPence,
			TotalPence:       details.PayableAmountPence,
			AmountPaidPence:  details.PayableAmountPence,
			InvoiceCreatedAt: details.CreatedAt,
			PaidAt:           details.PaidAt,
		},
	}

	if err := validateLaunchPaidCheckoutRequest(
		request,
	); err != nil {
		return launchPaidCheckoutRequest{}, err
	}

	return request, nil
}

func (s *Service) activateLaunchPaidCheckout(
	ctx context.Context,
	session *stripe.CheckoutSession,
) error {
	// Keep external promotional activation disabled
	// until renewal and recovery integration is ready.
	if !launchDiscountCheckoutReleased {
		return ErrLaunchDiscountNotReady
	}

	if session == nil ||
		session.Invoice == nil ||
		session.Subscription == nil ||
		session.Customer == nil ||
		session.Metadata["launch_request_id"] == "" {
		return ErrWebhookInvalid
	}

	writer, ok := s.repo.(launchPaidCheckoutWriter)
	if !ok {
		return ErrLaunchDiscountNotReady
	}

	subscription, err := s.subscriptionRetriever.Get(
		session.Subscription.ID,
	)
	if err != nil {
		return err
	}

	params := &stripe.InvoiceParams{}
	params.Context = ctx
	params.AddExpand("discounts")

	invoice, err := stripeinvoice.Get(
		session.Invoice.ID,
		params,
	)
	if err != nil {
		return err
	}

	details, err := extractLaunchStripeInvoice(
		invoice,
		subscription,
	)
	if err != nil {
		return err
	}

	request, err := buildLaunchPaidCheckoutRequest(
		session,
		details,
	)
	if err != nil {
		return err
	}

	return writer.CompleteLaunchPaidCheckout(
		ctx,
		request,
	)
}
