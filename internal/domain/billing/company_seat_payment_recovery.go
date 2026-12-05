package billing

import (
	"context"
	"net/url"
	"strings"

	"github.com/stripe/stripe-go/v86"
	stripeinvoice "github.com/stripe/stripe-go/v86/invoice"
)

type companySeatInvoiceRecovery struct {
	Status     string
	PaymentURL string
}

type companySeatInvoiceRecoveryRepository interface {
	UpdateCompanySeatPurchaseInvoiceState(
		context.Context,
		uint,
		string,
		string,
		string,
	) error
}

func companySeatInvoiceRecoveryState(
	stored *companySeatStoredPurchase,
	invoice *stripe.Invoice,
) (*companySeatInvoiceRecovery, error) {
	if stored == nil ||
		invoice == nil ||
		stored.InvoiceID == "" ||
		invoice.ID != stored.InvoiceID ||
		invoice.Customer == nil ||
		invoice.Customer.ID !=
			stored.Record.Preparation.CustomerID ||
		invoice.Parent == nil ||
		invoice.Parent.SubscriptionDetails == nil ||
		invoice.Parent.SubscriptionDetails.Subscription == nil ||
		invoice.Parent.SubscriptionDetails.Subscription.ID !=
			stored.Record.Preparation.SubscriptionID ||
		string(invoice.Currency) != "gbp" {
		return nil, ErrInvalidCompanySeatPayment
	}

	result := &companySeatInvoiceRecovery{}

	switch string(invoice.Status) {
	case "open":
		result.Status = "payment_pending"

		if invoice.HostedInvoiceURL != "" {
			paymentURL, err := url.Parse(
				invoice.HostedInvoiceURL,
			)

			if err != nil ||
				paymentURL.Scheme != "https" ||
				paymentURL.User != nil ||
				paymentURL.Port() != "" ||
				!strings.EqualFold(
					paymentURL.Hostname(),
					"invoice.stripe.com",
				) {
				return nil, ErrInvalidCompanySeatPayment
			}

			result.PaymentURL = invoice.HostedInvoiceURL
		}

	case "paid":
		if invoice.AmountRemaining != 0 {
			return nil, ErrInvalidCompanySeatPayment
		}

		// Only verified webhook reconciliation may
		// mark a purchase paid and activate seats.
		result.Status = "submitted"

	case "void":
		result.Status = "expired"

	case "uncollectible":
		// An uncollectible invoice may still be paid.
		// Do not release its purchase reservation.
		result.Status = "payment_pending"

	case "draft":
		result.Status = "submitted"

	default:
		return nil, ErrInvalidCompanySeatPayment
	}

	return result, nil
}

func (r *SQLRepository) UpdateCompanySeatPurchaseInvoiceState(
	ctx context.Context,
	userID uint,
	requestID string,
	invoiceID string,
	status string,
) error {
	if userID == 0 ||
		!companySeatRequestIDPattern.MatchString(requestID) ||
		invoiceID == "" {
		return ErrInvalidInput
	}

	switch status {
	case "submitted", "payment_pending", "expired":
	default:
		return ErrInvalidInput
	}

	result, err := r.db.ExecContext(ctx, `
        UPDATE company_seat_purchases
        SET status = CASE
                WHEN status = 'paid' THEN 'paid'
                WHEN status = 'expired' THEN 'expired'
                WHEN status = 'payment_pending'
                     AND $1 = 'submitted'
                    THEN 'payment_pending'
                ELSE $1
            END,
            updated_at = NOW()
        WHERE user_id = $2
          AND request_id = $3
          AND stripe_invoice_id = $4
          AND status IN (
              'submitted',
              'payment_pending',
              'paid',
              'expired'
          )
    `, status, userID, requestID, invoiceID)

	if err != nil {
		return err
	}

	affected, err := result.RowsAffected()

	if err != nil {
		return err
	}

	if affected != 1 {
		return ErrCompanySeatPurchaseConflict
	}

	return nil
}

func (s *Service) recoverCompanySeatInvoice(
	ctx context.Context,
	repo companySeatExecutionRepository,
	stored *companySeatStoredPurchase,
) (*CompanySeatPurchaseResult, error) {
	if stored == nil || stored.InvoiceID == "" {
		return nil, ErrCompanySeatPurchaseConflict
	}

	if stored.Status == "paid" ||
		stored.Status == "expired" ||
		stored.Status == "failed" {
		return companySeatPurchaseResponse(stored), nil
	}

	recoveryRepo, ok :=
		s.repo.(companySeatInvoiceRecoveryRepository)

	if !ok || s.cfg.SecretKey == "" {
		return nil, ErrCompanySeatPurchaseConflict
	}

	stripe.Key = s.cfg.SecretKey

	params := &stripe.InvoiceParams{}
	params.Context = ctx

	invoice, err := stripeinvoice.Get(
		stored.InvoiceID,
		params,
	)

	if err != nil {
		return nil, err
	}

	recovery, err := companySeatInvoiceRecoveryState(
		stored,
		invoice,
	)

	if err != nil {
		return nil, err
	}

	// A void invoice must not release the reservation
	// while Stripe still has a pending subscription update.
	if recovery.Status == "expired" {
		if s.subscriptionRetriever == nil {
			return nil, ErrCompanySeatPurchaseConflict
		}

		current, err := s.subscriptionRetriever.Get(
			stored.Record.Preparation.SubscriptionID,
		)

		if err != nil {
			return nil, err
		}

		if current == nil ||
			current.ID !=
				stored.Record.Preparation.SubscriptionID ||
			current.Customer == nil ||
			current.Customer.ID !=
				stored.Record.Preparation.CustomerID ||
			current.PendingUpdate != nil {
			return nil, ErrCompanySeatPurchaseConflict
		}

		lookup, err := companySeatCatalogueLookup(s.repo)

		if err != nil {
			return nil, err
		}

		resolved, err := resolveCompanySeatSubscription(
			ctx, current, lookup,
		)

		if err != nil {
			return nil, err
		}

		if resolved == nil ||
			resolved.PlanID !=
				stored.Record.Preparation.PlanID ||
			resolved.Quantity !=
				stored.Record.Preparation.CurrentQuantity {
			return nil, ErrCompanySeatPurchaseConflict
		}
	}

	err = recoveryRepo.UpdateCompanySeatPurchaseInvoiceState(
		ctx,
		stored.Record.Preparation.UserID,
		stored.Record.RequestID,
		stored.InvoiceID,
		recovery.Status,
	)

	if err != nil {
		return nil, err
	}

	latest, err := repo.GetCompanySeatPurchase(
		ctx,
		stored.Record.Preparation.UserID,
		stored.Record.RequestID,
	)

	if err != nil {
		return nil, err
	}

	if latest == nil ||
		latest.InvoiceID != stored.InvoiceID {
		return nil, ErrCompanySeatPurchaseConflict
	}

	result := companySeatPurchaseResponse(latest)

	if latest.Status == "payment_pending" {
		result.PaymentURL = recovery.PaymentURL
	}

	return result, nil
}

var _ companySeatInvoiceRecoveryRepository = (*SQLRepository)(nil)
