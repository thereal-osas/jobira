package billing

import (
	"context"
	"encoding/json"
	"fmt"
	"time"

	"github.com/rodrigueghenda/jobira/internal/domain/referrals"
	"github.com/stripe/stripe-go/v86"
	stripeinvoice "github.com/stripe/stripe-go/v86/invoice"
)

// Keep the existing verified billing handler intact.
// Referral processing occurs only after billing succeeds.
func (s *Service) handleVerifiedWebhookEventCore(
	ctx context.Context,
	event stripe.Event,
) error {
	if err := s.handleVerifiedBillingEvent(
		ctx, event,
	); err != nil {
		return err
	}

	if !commercialReferralBillingReleased ||
		string(event.Type) != "invoice.paid" {
		return nil
	}

	var invoice stripe.Invoice

	if err := json.Unmarshal(
		event.Data.Raw, &invoice,
	); err != nil {
		return err
	}

	return s.handleCommercialReferralPaidInvoice(
		ctx, &invoice,
	)
}

func commercialReferralInvoiceCandidate(
	invoice *stripe.Invoice,
) bool {
	if invoice == nil ||
		string(invoice.Status) != "paid" ||
		invoice.AmountPaid <= 0 {
		return false
	}

	switch string(invoice.BillingReason) {
	case "subscription_create", "subscription_cycle":
	default:
		return false
	}

	return invoice.Parent != nil &&
		invoice.Parent.SubscriptionDetails != nil &&
		invoice.Parent.SubscriptionDetails.Subscription != nil
}

func validateCommercialReferralInvoiceIdentity(
	eventInvoice *stripe.Invoice,
	freshInvoice *stripe.Invoice,
	now time.Time,
) error {
	if !commercialReferralInvoiceCandidate(eventInvoice) ||
		!commercialReferralInvoiceCandidate(freshInvoice) ||
		now.IsZero() {
		return ErrWebhookInvalid
	}

	event := commercialPaidInvoiceHistoryEvidence(
		eventInvoice,
	)

	fresh := commercialPaidInvoiceHistoryEvidence(
		freshInvoice,
	)

	if event != fresh ||
		!validLaunchStripeIdentifier(
			fresh.InvoiceID, "in_",
		) ||
		!validLaunchStripeIdentifier(
			fresh.CustomerID, "cus_",
		) ||
		!validLaunchStripeIdentifier(
			fresh.SubscriptionID, "sub_",
		) ||
		fresh.Currency != "gbp" ||
		fresh.PaidAt.IsZero() ||
		fresh.PaidAt.After(now) ||
		freshInvoice.Created <= 0 ||
		fresh.PaidAt.Before(
			time.Unix(freshInvoice.Created, 0),
		) ||
		freshInvoice.AmountRemaining != 0 ||
		freshInvoice.AmountPaid != freshInvoice.Total ||
		freshInvoice.AmountPaid != freshInvoice.AmountDue {
		return ErrWebhookInvalid
	}

	return nil
}

// This initial path supports ordinary single-plan invoices.
// Discounted invoices require their own persisted authorization.
func commercialReferralOrdinaryInvoicePrice(
	invoice *stripe.Invoice,
) (string, error) {
	if invoice == nil ||
		invoice.Lines == nil ||
		invoice.Lines.HasMore ||
		len(invoice.Lines.Data) != 1 ||
		len(invoice.Discounts) != 0 ||
		len(invoice.TotalDiscountAmounts) != 0 ||
		invoice.Subtotal != invoice.Total ||
		invoice.Total <= 0 {
		return "", ErrWebhookInvalid
	}

	line := invoice.Lines.Data[0]

	if line == nil ||
		line.Quantity != 1 ||
		line.Amount != invoice.Total ||
		string(line.Currency) != "gbp" {
		return "", ErrWebhookInvalid
	}

	raw, err := json.Marshal(line)
	if err != nil {
		return "", err
	}

	var wire struct {
		Invoice string `json:"invoice"`
		Pricing struct {
			Type         string `json:"type"`
			PriceDetails struct {
				Price json.RawMessage `json:"price"`
			} `json:"price_details"`
		} `json:"pricing"`
		Parent struct {
			Type                    string `json:"type"`
			SubscriptionItemDetails struct {
				Subscription json.RawMessage `json:"subscription"`
				Proration    bool            `json:"proration"`
			} `json:"subscription_item_details"`
		} `json:"parent"`
	}

	if err := json.Unmarshal(raw, &wire); err != nil {
		return "", err
	}

	identity := commercialPaidInvoiceHistoryEvidence(
		invoice,
	)

	if wire.Invoice != invoice.ID ||
		wire.Pricing.Type != "price_details" ||
		wire.Parent.Type != "subscription_item_details" ||
		wire.Parent.SubscriptionItemDetails.Proration ||
		launchStripeReferenceID(
			wire.Parent.SubscriptionItemDetails.Subscription,
		) != identity.SubscriptionID {
		return "", ErrWebhookInvalid
	}

	priceID := launchStripeReferenceID(
		wire.Pricing.PriceDetails.Price,
	)

	if !validLaunchStripeIdentifier(priceID, "price_") {
		return "", ErrWebhookInvalid
	}

	return priceID, nil
}

func buildCommercialReferralBillingPayment(
	invoice *stripe.Invoice,
	owner commercialReferralPaymentOwner,
	priceID string,
	firstInvoiceID string,
) (referrals.CommercialBillingPayment, error) {
	var request referrals.CommercialBillingPayment

	evidence := commercialPaidInvoiceHistoryEvidence(
		invoice,
	)

	if owner.UserID == 0 ||
		owner.PlanID == 0 ||
		owner.PriceID != priceID ||
		!validLaunchStripeIdentifier(priceID, "price_") ||
		!validLaunchStripeIdentifier(
			firstInvoiceID, "in_",
		) ||
		!evidence.Paid ||
		evidence.AmountPaidPence <= 0 ||
		evidence.Currency != "gbp" ||
		evidence.PaidAt.IsZero() {
		return request, ErrWebhookInvalid
	}

	request = referrals.CommercialBillingPayment{
		Payment: referrals.CommercialSubscriptionPayment{
			UserID:          owner.UserID,
			PlanID:          owner.PlanID,
			InvoiceID:       evidence.InvoiceID,
			CustomerID:      evidence.CustomerID,
			SubscriptionID:  evidence.SubscriptionID,
			PriceID:         priceID,
			AccountFamily:   owner.AccountFamily,
			BillingInterval: owner.BillingInterval,
			Currency:        evidence.Currency,
			AmountPaidPence: evidence.AmountPaidPence,
			PaidAt:          evidence.PaidAt,
		},
		FirstPaidInvoiceID:     firstInvoiceID,
		PaymentHistoryVerified: true,
		LaunchStart:            owner.LaunchStart,
		LaunchEnabled:          owner.LaunchEnabled,
	}

	return request, nil
}

func (s *Service) handleCommercialReferralPaidInvoice(
	ctx context.Context,
	eventInvoice *stripe.Invoice,
) error {
	if !commercialReferralBillingReleased {
		return nil
	}

	if !commercialReferralInvoiceCandidate(eventInvoice) {
		return nil
	}

	repository, ok :=
		s.repo.(commercialReferralBillingRepository)

	if !ok {
		return errCommercialReferralBillingNotReady
	}

	if !validLaunchStripeIdentifier(
		eventInvoice.ID, "in_",
	) {
		return ErrWebhookInvalid
	}

	params := &stripe.InvoiceParams{}
	params.Context = ctx
	params.AddExpand("discounts")

	invoice, err := stripeinvoice.Get(
		eventInvoice.ID, params,
	)

	if err != nil {
		return fmt.Errorf("Fresh Stripe invoice retrieval: %w", err)
	}

	if err := validateCommercialReferralInvoiceIdentity(
		eventInvoice,
		invoice,
		time.Now().UTC(),
	); err != nil {
		return fmt.Errorf("Commercial invoice identity verification: %w", err)
	}

	if commercialReferralInvoiceHasDiscount(invoice) {
		return s.handleCommercialReferralDiscountedInvoice(
			ctx, repository, invoice,
		)
	}

	priceID, err := commercialReferralOrdinaryInvoicePrice(
		invoice,
	)

	if err != nil {
		return fmt.Errorf("Ordinary invoice price verification: %w", err)
	}

	evidence := commercialPaidInvoiceHistoryEvidence(
		invoice,
	)

	owner, err := repository.GetCommercialReferralPaymentOwner(
		ctx,
		evidence.CustomerID,
		evidence.SubscriptionID,
		priceID,
	)

	if err != nil {
		return fmt.Errorf("Ordinary payment ownership verification: %w", err)
	}

	firstInvoiceID, err := retrieveCommercialFirstPaidInvoice(
		ctx,
		evidence.CustomerID,
		evidence.InvoiceID,
	)

	if err != nil {
		return fmt.Errorf("Ordinary first paid invoice verification: %w", err)
	}

	request, err := buildCommercialReferralBillingPayment(
		invoice,
		owner,
		priceID,
		firstInvoiceID,
	)

	if err != nil {
		return fmt.Errorf("Ordinary commercial payment construction: %w", err)
	}

	if err := repository.ProcessCommercialReferralBillingPayment(
		ctx, request,
	); err != nil {
		return fmt.Errorf("Commercial payment transaction: %w", err)
	}

	return nil
}
