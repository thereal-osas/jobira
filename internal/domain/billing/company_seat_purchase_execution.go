package billing

import (
	"context"
	"database/sql"
	"errors"
	"time"
)

type CompanySeatPurchaseResult struct {
	RequestID  string `json:"request_id"`
	InvoiceID  string `json:"invoice_id,omitempty"`
	PaymentURL string `json:"payment_url,omitempty"`
	Quantity   int64  `json:"requested_quantity"`
	Status     string `json:"status"`
}

type companySeatStoredPurchase struct {
	Record    companySeatPurchaseRecord
	InvoiceID string
	Status    string
}

type companySeatExecutionRepository interface {
	ReserveCompanySeatPurchase(
		context.Context,
		*companySeatPurchaseRecord,
	) error

	BindCompanySeatPurchaseInvoice(
		context.Context,
		*companySeatPurchaseRecord,
		string,
	) error

	GetCompanySeatPurchase(
		context.Context,
		uint,
		string,
	) (*companySeatStoredPurchase, error)
}

func (r *SQLRepository) GetCompanySeatPurchase(
	ctx context.Context,
	userID uint,
	requestID string,
) (*companySeatStoredPurchase, error) {
	if userID == 0 ||
		!companySeatRequestIDPattern.MatchString(requestID) {
		return nil, ErrInvalidInput
	}

	var result companySeatStoredPurchase

	record := &result.Record
	p := &record.Preparation

	err := r.db.QueryRowContext(ctx, `
        SELECT
            request_id,
            user_id,
            plan_id,
            stripe_customer_id,
            stripe_subscription_id,
            stripe_subscription_item_id,
            stripe_price_id,
            billing_interval,
            previous_quantity,
            requested_quantity,
            unit_amount_pence,
            paid_period_end,
            proration_at,
            COALESCE(stripe_invoice_id, ''),
            status
        FROM company_seat_purchases
        WHERE user_id = $1
          AND request_id = $2
    `, userID, requestID).Scan(
		&record.RequestID,
		&p.UserID,
		&p.PlanID,
		&p.CustomerID,
		&p.SubscriptionID,
		&p.SeatItemID,
		&p.SeatPriceID,
		&p.Interval,
		&p.CurrentQuantity,
		&p.RequestedQuantity,
		&p.UnitAmountPence,
		&p.PeriodEnd,
		&record.ProrationAt,
		&result.InvoiceID,
		&result.Status,
	)

	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil
	}

	if err != nil {
		return nil, err
	}

	return &result, nil
}

func companySeatPurchaseRetryAllowed(
	stored *companySeatStoredPurchase,
	userID uint,
	quantity int64,
	now time.Time,
) error {
	if stored == nil ||
		userID == 0 ||
		stored.Record.Preparation.UserID != userID ||
		stored.Record.Preparation.RequestedQuantity != quantity {
		return ErrCompanySeatPurchaseConflict
	}

	switch stored.Status {
	case "submitted", "payment_pending", "paid", "expired":
		if stored.InvoiceID == "" {
			return ErrCompanySeatPurchaseConflict
		}

		return nil

	case "prepared":
		if stored.InvoiceID != "" ||
			stored.Record.ProrationAt.IsZero() ||
			stored.Record.ProrationAt.After(now) ||
			!stored.Record.Preparation.PeriodEnd.After(now) ||
			now.Sub(stored.Record.ProrationAt) >= 23*time.Hour {
			return ErrCompanySeatPurchaseConflict
		}

		return nil

	default:
		return ErrCompanySeatPurchaseConflict
	}
}

func companySeatPurchaseResponse(
	stored *companySeatStoredPurchase,
) *CompanySeatPurchaseResult {
	return &CompanySeatPurchaseResult{
		RequestID: stored.Record.RequestID,
		InvoiceID: stored.InvoiceID,
		Quantity:  stored.Record.Preparation.RequestedQuantity,
		Status:    stored.Status,
	}
}

func (s *Service) ExecuteCompanySeatPurchase(
	ctx context.Context,
	userID uint,
	requestID string,
	req CompanySeatPurchaseRequest,
) (*CompanySeatPurchaseResult, error) {
	if userID == 0 ||
		!companySeatRequestIDPattern.MatchString(requestID) ||
		req.Quantity <= 0 ||
		req.Quantity > 2147483643 {
		return nil, ErrInvalidInput
	}

	repo, ok := s.repo.(companySeatExecutionRepository)

	if !ok {
		return nil, ErrCompanySeatPurchaseForbidden
	}

	stored, err := repo.GetCompanySeatPurchase(
		ctx, userID, requestID,
	)

	if err != nil {
		return nil, err
	}

	if stored == nil {
		prepared, err := s.prepareCompanySeatPurchase(
			ctx, userID, req,
		)

		if err != nil {
			return nil, err
		}

		record := companySeatPurchaseRecord{
			RequestID:   requestID,
			Preparation: *prepared,
			ProrationAt: time.Now().UTC().Truncate(time.Second),
		}

		if err := repo.ReserveCompanySeatPurchase(
			ctx, &record,
		); err != nil {
			return nil, err
		}

		stored = &companySeatStoredPurchase{
			Record: record,
			Status: "prepared",
		}
	}

	if err := companySeatPurchaseRetryAllowed(
		stored,
		userID,
		req.Quantity,
		time.Now().UTC(),
	); err != nil {
		return nil, err
	}

	// A recorded invoice must never trigger another purchase.
	if stored.InvoiceID != "" {
		return s.recoverCompanySeatInvoice(ctx, repo, stored)
	}

	// Recheck current local account ownership and eligibility.
	reader, ok := s.repo.(companySeatPurchaseAccountReader)

	if !ok {
		return nil, ErrCompanySeatPurchaseForbidden
	}

	account, err := reader.GetCompanySeatPurchaseAccount(
		ctx, userID,
	)

	if err != nil {
		return nil, err
	}

	p := stored.Record.Preparation

	if account == nil ||
		account.UserID != userID ||
		account.PlanID != p.PlanID ||
		account.CustomerID != p.CustomerID ||
		account.SubscriptionID != p.SubscriptionID ||
		!account.PeriodEnd.Equal(p.PeriodEnd) {
		return nil, ErrCompanySeatPurchaseConflict
	}

	// Initialise the configured Stripe retriever and verify
	// the subscription still belongs to this customer.
	if s.subscriptionRetriever == nil {
		return nil, ErrCompanySeatPurchaseConflict
	}

	current, err := s.subscriptionRetriever.Get(
		p.SubscriptionID,
	)

	if err != nil {
		return nil, err
	}

	if current == nil ||
		current.ID != p.SubscriptionID ||
		current.Customer == nil ||
		current.Customer.ID != p.CustomerID {
		return nil, ErrCompanySeatPurchaseConflict
	}

	// Revalidate the complete purchase eligibility before
	// submitting any unbound purchase to Stripe.
	refreshed, err := s.prepareCompanySeatPurchase(
		ctx,
		userID,
		req,
	)

	if err != nil {
		// Preserve the reservation when the provider state
		// has changed or the earlier submission is ambiguous.
		return nil, err
	}

	if err := validateCompanySeatRetryPreparation(
		stored.Record.Preparation,
		refreshed,
	); err != nil {
		return nil, err
	}

	// Use the original persisted request and proration timestamp.
	// A retry must send identical Stripe parameters.
	result, err := submitCompanySeatPurchase(
		ctx,
		&stored.Record,
		stripeCompanySeatUpdate,
	)

	if err != nil {
		// Preserve the prepared record because Stripe may have
		// processed the request before the connection failed.
		return nil, err
	}

	if err := repo.BindCompanySeatPurchaseInvoice(
		ctx,
		&stored.Record,
		result.LatestInvoice.ID,
	); err != nil {
		return nil, err
	}

	// Read the authoritative state. A webhook may already have
	// completed payment reconciliation.
	stored, err = repo.GetCompanySeatPurchase(
		ctx, userID, requestID,
	)

	if err != nil {
		return nil, err
	}

	if stored == nil ||
		stored.InvoiceID != result.LatestInvoice.ID {
		return nil, ErrCompanySeatPurchaseConflict
	}

	return s.recoverCompanySeatInvoice(ctx, repo, stored)
}

var _ companySeatExecutionRepository = (*SQLRepository)(nil)
