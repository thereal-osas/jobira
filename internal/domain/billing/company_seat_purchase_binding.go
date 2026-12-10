package billing

import (
	"context"
	"database/sql"
	"errors"
	"strings"
	"time"
)

func (r *SQLRepository) BindCompanySeatPurchaseInvoice(
	ctx context.Context,
	record *companySeatPurchaseRecord,
	invoiceID string,
) error {
	if record == nil ||
		!companySeatRequestIDPattern.MatchString(record.RequestID) ||
		strings.TrimSpace(invoiceID) == "" {
		return ErrInvalidInput
	}

	p := record.Preparation

	result, err := r.db.ExecContext(ctx, `
        UPDATE company_seat_purchases
        SET stripe_invoice_id = $1,
            status = CASE
                WHEN status = 'prepared' THEN 'submitted'
                ELSE status
            END,
            updated_at = NOW()
        WHERE request_id = $2
          AND user_id = $3
          AND plan_id = $4
          AND stripe_customer_id = $5
          AND stripe_subscription_id = $6
          AND stripe_price_id = $7
          AND previous_quantity = $8
          AND requested_quantity = $9
          AND paid_period_end = $10
          AND proration_at = $11
          AND status IN (
              'prepared',
              'submitted',
              'payment_pending',
              'paid'
          )
          AND (
              stripe_invoice_id IS NULL
              OR stripe_invoice_id = $1
          )
    `,
		invoiceID,
		record.RequestID,
		p.UserID,
		p.PlanID,
		p.CustomerID,
		p.SubscriptionID,
		p.SeatPriceID,
		p.CurrentQuantity,
		p.RequestedQuantity,
		p.PeriodEnd,
		record.ProrationAt,
	)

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

func validateCompanySeatPurchaseBinding(
	evidence companySeatPaymentEvidence,
	expected companySeatPaymentExpectation,
	previousQuantity int64,
) error {
	if strings.TrimSpace(evidence.InvoiceID) == "" ||
		evidence.CustomerID != expected.CustomerID ||
		evidence.SubscriptionID != expected.SubscriptionID ||
		expected.UserID == 0 ||
		expected.PlanID == 0 ||
		previousQuantity < 0 ||
		expected.Items.Quantity <= previousQuantity ||
		strings.TrimSpace(expected.Items.SeatPriceID) == "" ||
		expected.PeriodEnd.IsZero() ||
		evidence.Status != "paid" ||
		evidence.Currency != "gbp" ||
		evidence.AmountRemaining != 0 {
		return ErrInvalidCompanySeatPayment
	}

	return nil
}

func markBoundCompanySeatPurchasePaid(
	ctx context.Context,
	tx *sql.Tx,
	evidence companySeatPaymentEvidence,
	expected companySeatPaymentExpectation,
	previousQuantity int64,
) error {
	if err := validateCompanySeatPurchaseBinding(
		evidence,
		expected,
		previousQuantity,
	); err != nil {
		return err
	}

	var requestID string
	var unitAmountPence int
	var prorationAt time.Time

	err := tx.QueryRowContext(ctx, `
        SELECT request_id, unit_amount_pence, proration_at
        FROM company_seat_purchases
        WHERE stripe_invoice_id = $1
          AND user_id = $2
          AND plan_id = $3
          AND stripe_customer_id = $4
          AND stripe_subscription_id = $5
          AND stripe_price_id = $6
          AND billing_interval = $7
          AND previous_quantity = $8
          AND requested_quantity = $9
          AND paid_period_end = $10
          AND (
              stripe_subscription_item_id = ''
              OR stripe_subscription_item_id = $11
          )
          AND status IN (
              'submitted',
              'payment_pending'
          )
          AND proration_at <= $12
        FOR UPDATE
    `,
		evidence.InvoiceID,
		expected.UserID,
		expected.PlanID,
		expected.CustomerID,
		expected.SubscriptionID,
		expected.Items.SeatPriceID,
		expected.Items.Interval,
		previousQuantity,
		expected.Items.Quantity,
		expected.PeriodEnd,
		expected.Items.SeatItemID,
		evidence.PaidAt,
	).Scan(&requestID, &unitAmountPence, &prorationAt)

	if errors.Is(err, sql.ErrNoRows) {
		return ErrCompanySeatPurchaseConflict
	}

	if err != nil {
		return err
	}

	if err := validateBoundCompanySeatMoney(
		evidence,
		expected,
		previousQuantity,
		unitAmountPence,
		prorationAt,
	); err != nil {
		return err
	}

	result, err := tx.ExecContext(ctx, `
        UPDATE company_seat_purchases
        SET status = 'paid',
            stripe_subscription_item_id = $1,
            updated_at = NOW()
        WHERE request_id = $2
          AND stripe_invoice_id = $3
          AND status IN (
              'submitted',
              'payment_pending'
          )
    `,
		expected.Items.SeatItemID,
		requestID,
		evidence.InvoiceID,
	)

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
