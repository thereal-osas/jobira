package billing

import (
	"context"
	"database/sql"
	"errors"

	"github.com/stripe/stripe-go/v86"
	stripeinvoice "github.com/stripe/stripe-go/v86/invoice"
)

type launchPaidRenewalIdentity struct {
	RequestID string
	UserID    uint
	PlanID    uint
}

type launchPaidRenewalReader interface {
	GetLaunchPaidRenewalIdentity(
		context.Context,
		string,
	) (*launchPaidRenewalIdentity, error)
}

func (r *SQLRepository) GetLaunchPaidRenewalIdentity(
	ctx context.Context,
	invoiceID string,
) (*launchPaidRenewalIdentity, error) {
	if !validLaunchStripeIdentifier(invoiceID, "in_") {
		return nil, ErrInvalidInput
	}

	var identity launchPaidRenewalIdentity

	err := r.db.QueryRowContext(ctx, `
        SELECT request_id, user_id, plan_id
        FROM launch_payment_authorizations
        WHERE stripe_invoice_id = $1
          AND payment_kind = 'renewal'
    `, invoiceID).Scan(
		&identity.RequestID,
		&identity.UserID,
		&identity.PlanID,
	)

	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil
	}

	if err != nil {
		return nil, err
	}

	return &identity, nil
}

func buildLaunchPaidRenewalRequest(
	identity launchPaidRenewalIdentity,
	details launchStripeInvoiceDetails,
) (launchPaidRenewalRequest, error) {
	request := launchPaidRenewalRequest{
		UserID:      identity.UserID,
		PlanID:      identity.PlanID,
		PeriodStart: details.PeriodStart,
		PeriodEnd:   details.PeriodEnd,
		Evidence: launchPaidInvoiceEvidence{
			RequestID:            identity.RequestID,
			CustomerID:           details.CustomerID,
			SubscriptionID:       details.SubscriptionID,
			InvoiceID:            details.InvoiceID,
			PriceID:              details.PriceID,
			CouponID:             details.CouponID,
			Currency:             "gbp",
			Paid:                 true,
			CompleteLines:        true,
			Quantity:             1,
			SubtotalPence:        details.BaseAmountPence,
			DiscountPence:        details.DiscountAmountPence,
			TotalPence:           details.PayableAmountPence,
			AmountPaidPence:      details.PayableAmountPence,
			AmountRemainingPence: 0,
			TaxPence:             0,
			InvoiceCreatedAt:     details.CreatedAt,
			PaidAt:               details.PaidAt,
		},
	}

	if err := validateLaunchPaidRenewalRequest(
		request,
	); err != nil {
		return launchPaidRenewalRequest{}, err
	}

	return request, nil
}

func (s *Service) handleLaunchPaidRenewal(
	ctx context.Context,
	eventInvoice *stripe.Invoice,
) (bool, error) {
	if !launchRenewalEventEligible(eventInvoice) {
		return false, nil
	}

	reader, ok := s.repo.(launchPaidRenewalReader)
	if !ok {
		if eventInvoice.Metadata["launch_request_id"] != "" {
			return true, ErrLaunchDiscountNotReady
		}
		return false, nil
	}

	identity, err := reader.GetLaunchPaidRenewalIdentity(
		ctx, eventInvoice.ID,
	)
	if err != nil {
		return true, err
	}

	if identity == nil {
		if eventInvoice.Metadata["launch_request_id"] != "" {
			return true, ErrWebhookInvalid
		}
		return false, nil
	}

	if !launchDiscountCheckoutReleased {
		return true, ErrLaunchDiscountNotReady
	}

	writer, ok := s.repo.(launchPaidRenewalWriter)
	if !ok {
		return true, ErrLaunchDiscountNotReady
	}

	customerID, subscriptionID, err :=
		launchRenewalEventIdentity(eventInvoice)

	if err != nil {
		return true, err
	}

	params := &stripe.InvoiceParams{}
	params.Context = ctx
	params.AddExpand("discounts")

	invoice, err := stripeinvoice.Get(
		eventInvoice.ID, params,
	)
	if err != nil {
		return true, err
	}

	freshCustomerID, freshSubscriptionID, err :=
		launchRenewalEventIdentity(invoice)

	if err != nil {
		return true, err
	}

	if invoice.ID != eventInvoice.ID ||
		freshCustomerID != customerID ||
		freshSubscriptionID != subscriptionID ||
		invoice.Created != eventInvoice.Created ||
		invoice.Metadata["launch_request_id"] != identity.RequestID {
		return true, ErrWebhookInvalid
	}

	subscription, err := s.subscriptionRetriever.Get(
		subscriptionID,
	)
	if err != nil {
		return true, err
	}

	details, err := extractLaunchStripeInvoiceForReason(
		invoice,
		subscription,
		"subscription_cycle",
	)
	if err != nil {
		return true, err
	}

	request, err := buildLaunchPaidRenewalRequest(
		*identity, details,
	)
	if err != nil {
		return true, err
	}

	return true, writer.CompleteLaunchPaidRenewal(
		ctx, request,
	)
}
