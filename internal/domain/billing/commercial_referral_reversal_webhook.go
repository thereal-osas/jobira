package billing

import (
	"context"
	"encoding/json"

	"github.com/rodrigueghenda/jobira/internal/domain/referrals"
	"github.com/stripe/stripe-go/v86"
	"github.com/stripe/stripe-go/v86/charge"
	"github.com/stripe/stripe-go/v86/dispute"
	"github.com/stripe/stripe-go/v86/invoice"
	"github.com/stripe/stripe-go/v86/invoicepayment"
)

func commercialChargeFullyRefunded(c *stripe.Charge) bool {
	return c != nil &&
		c.Paid &&
		c.Captured &&
		c.Refunded &&
		c.AmountCaptured > 0 &&
		c.AmountRefunded == c.AmountCaptured
}

func commercialDisputeLost(d *stripe.Dispute) bool {
	return d != nil &&
		string(d.Status) == "lost" &&
		d.Amount > 0
}

func (s *Service) handleCommercialReferralReversalEvent(
	ctx context.Context,
	event stripe.Event,
) error {
	if !commercialReferralBillingReleased {
		return nil
	}

	if event.Data == nil {
		return ErrWebhookInvalid
	}

	var chargeID string
	var verifiedDispute *stripe.Dispute

	switch string(event.Type) {
	case "charge.refunded":
		var payload stripe.Charge

		if err := json.Unmarshal(event.Data.Raw, &payload); err != nil {
			return ErrWebhookInvalid
		}

		chargeID = payload.ID

	case "charge.dispute.closed":
		var payload stripe.Dispute

		if err := json.Unmarshal(event.Data.Raw, &payload); err != nil {
			return ErrWebhookInvalid
		}

		if !validLaunchStripeIdentifier(payload.ID, "dp_") && !validLaunchStripeIdentifier(payload.ID, "du_") {
			return ErrWebhookInvalid
		}

		params := &stripe.DisputeParams{}
		params.Context = ctx

		current, err := dispute.Get(payload.ID, params)

		if err != nil {
			return err
		}

		if current == nil ||
			current.ID != payload.ID ||
			current.Livemode != event.Livemode {
			return ErrWebhookInvalid
		}

		if !commercialDisputeLost(current) {
			return nil
		}

		if current.Charge == nil {
			return ErrWebhookInvalid
		}

		verifiedDispute = current
		chargeID = current.Charge.ID

	default:
		return nil
	}

	if !validLaunchStripeIdentifier(chargeID, "ch_") {
		return ErrWebhookInvalid
	}

	chargeParams := &stripe.ChargeParams{}
	chargeParams.Context = ctx

	currentCharge, err := charge.Get(chargeID, chargeParams)

	if err != nil {
		return err
	}

	if currentCharge == nil ||
		currentCharge.ID != chargeID ||
		currentCharge.Livemode != event.Livemode {
		return ErrWebhookInvalid
	}

	fullyRefunded, settlementErr := verifyCommercialRefundSettlement(ctx, currentCharge)
	if settlementErr != nil {
		return settlementErr
	}
	disputeLost := commercialDisputeLost(verifiedDispute)

	if !fullyRefunded && !disputeLost {
		return nil
	}

	if currentCharge.PaymentIntent == nil {
		return nil
	}

	if !currentCharge.Paid ||
		!currentCharge.Captured ||
		currentCharge.AmountCaptured <= 0 {
		return ErrWebhookInvalid
	}

	if verifiedDispute != nil &&
		(verifiedDispute.PaymentIntent == nil ||
			verifiedDispute.PaymentIntent.ID != currentCharge.PaymentIntent.ID ||
			verifiedDispute.Currency != currentCharge.Currency) {
		return ErrWebhookInvalid
	}

	paymentIntentID := currentCharge.PaymentIntent.ID

	if !validLaunchStripeIdentifier(paymentIntentID, "pi_") {
		return ErrWebhookInvalid
	}

	params := &stripe.InvoicePaymentListParams{
		Payment: &stripe.InvoicePaymentListPaymentParams{
			Type:          stripe.String("payment_intent"),
			PaymentIntent: stripe.String(paymentIntentID),
		},
		Status: stripe.String("paid"),
	}

	params.Context = ctx

	iterator := invoicepayment.List(params)

	var matched *stripe.InvoicePayment

	for iterator.Next() {
		payment := iterator.InvoicePayment()

		if payment == nil ||
			payment.Payment == nil ||
			payment.Payment.PaymentIntent == nil ||
			payment.Payment.PaymentIntent.ID != paymentIntentID ||
			payment.Status != "paid" ||
			payment.Invoice == nil ||
			payment.Livemode != event.Livemode {
			return ErrWebhookInvalid
		}

		if matched != nil {
			return ErrWebhookInvalid
		}

		matched = payment
	}

	if err := iterator.Err(); err != nil {
		return err
	}

	// Non-invoice payments are outside referral qualification.
	if matched == nil {
		return nil
	}

	invoiceParams := &stripe.InvoiceParams{}
	invoiceParams.Context = ctx

	currentInvoice, err := invoice.Get(
		matched.Invoice.ID, invoiceParams,
	)

	if err != nil {
		return err
	}

	if currentInvoice == nil ||
		currentInvoice.ID != matched.Invoice.ID ||
		currentInvoice.Livemode != event.Livemode {
		return ErrWebhookInvalid
	}

	if currentInvoice.Parent == nil ||
		currentInvoice.Parent.SubscriptionDetails == nil ||
		currentInvoice.Parent.SubscriptionDetails.Subscription == nil {
		return nil
	}

	if currentInvoice.Customer == nil ||
		currentCharge.Customer == nil ||
		currentInvoice.Customer.ID != currentCharge.Customer.ID ||
		string(currentInvoice.Status) != "paid" ||
		string(currentInvoice.Currency) != "gbp" ||
		currentInvoice.Currency != currentCharge.Currency ||
		matched.Currency != currentInvoice.Currency ||
		currentInvoice.AmountPaid <= 0 ||
		matched.AmountPaid != currentInvoice.AmountPaid ||
		currentCharge.AmountCaptured != matched.AmountPaid {
		return ErrWebhookInvalid
	}

	subscriptionID :=
		currentInvoice.Parent.SubscriptionDetails.Subscription.ID

	return s.processCommercialReferralReversal(
		ctx,
		referrals.CommercialPaymentReversalEvidence{
			InvoiceID:      currentInvoice.ID,
			CustomerID:     currentInvoice.Customer.ID,
			SubscriptionID: subscriptionID,
			FullyRefunded:  fullyRefunded,
			DisputeLost:    disputeLost,
			StripeVerified: true,
		},
	)
}
