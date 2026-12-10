package referrals

import (
	"context"
	"database/sql"
)

func storeCommercialPaymentReversalTx(
	ctx context.Context,
	tx *sql.Tx,
	evidence CommercialPaymentReversalEvidence,
) error {
	result, err := tx.ExecContext(ctx, `
        INSERT INTO commercial_payment_reversals (
            stripe_invoice_id,
            stripe_customer_id,
            stripe_subscription_id,
            fully_refunded,
            dispute_lost
        )
        VALUES ($1, $2, $3, $4, $5)
        ON CONFLICT (stripe_invoice_id)
        DO UPDATE SET
            fully_refunded =
                commercial_payment_reversals.fully_refunded
                OR EXCLUDED.fully_refunded,
            dispute_lost =
                commercial_payment_reversals.dispute_lost
                OR EXCLUDED.dispute_lost,
            updated_at = NOW()
        WHERE commercial_payment_reversals.stripe_customer_id =
              EXCLUDED.stripe_customer_id
          AND commercial_payment_reversals.stripe_subscription_id =
              EXCLUDED.stripe_subscription_id
    `,
		evidence.InvoiceID,
		evidence.CustomerID,
		evidence.SubscriptionID,
		evidence.FullyRefunded,
		evidence.DisputeLost,
	)

	if err != nil {
		return err
	}

	affected, err := result.RowsAffected()

	if err != nil {
		return err
	}

	if affected != 1 {
		return errCommercialPaymentBinding
	}

	return nil
}

func applyStoredCommercialReversalTx(
	ctx context.Context,
	tx *sql.Tx,
	payment CommercialSubscriptionPayment,
) error {
	var customerID, subscriptionID string
	var fullyRefunded, disputeLost bool

	err := tx.QueryRowContext(ctx, `
        SELECT stripe_customer_id,
               stripe_subscription_id,
               fully_refunded,
               dispute_lost
        FROM commercial_payment_reversals
        WHERE stripe_invoice_id = $1
    `, payment.InvoiceID).Scan(
		&customerID,
		&subscriptionID,
		&fullyRefunded,
		&disputeLost,
	)

	if err == sql.ErrNoRows {
		return nil
	}

	if err != nil {
		return err
	}

	if customerID != payment.CustomerID ||
		subscriptionID != payment.SubscriptionID {
		return errCommercialPaymentBinding
	}

	result, err := tx.ExecContext(ctx, `
        UPDATE commercial_subscription_payments
        SET fully_refunded = fully_refunded OR $2,
            dispute_lost = dispute_lost OR $3
        WHERE stripe_invoice_id = $1
          AND stripe_customer_id = $4
          AND stripe_subscription_id = $5
    `,
		payment.InvoiceID,
		fullyRefunded,
		disputeLost,
		customerID,
		subscriptionID,
	)

	if err != nil {
		return err
	}

	affected, err := result.RowsAffected()

	if err != nil {
		return err
	}

	if affected != 1 {
		return errCommercialPaymentBinding
	}

	return nil
}

// Use a transaction-scoped lock shared by payment and reversal
// processing. PostgreSQL releases it on commit or rollback.
func lockCommercialPaymentInvoiceTx(
	ctx context.Context,
	tx *sql.Tx,
	invoiceID string,
) error {
	if tx == nil ||
		!validCommercialPaymentID(invoiceID, "in_") {
		return ErrInvalidInput
	}

	_, err := tx.ExecContext(ctx, `
        SELECT pg_advisory_xact_lock(
            hashtextextended($1::text, 214065)
        )
    `, invoiceID)

	return err
}
