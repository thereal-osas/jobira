CREATE TABLE commercial_payment_reversals (
    stripe_invoice_id TEXT PRIMARY KEY,
    stripe_customer_id TEXT NOT NULL,
    stripe_subscription_id TEXT NOT NULL,
    fully_refunded BOOLEAN NOT NULL DEFAULT FALSE,
    dispute_lost BOOLEAN NOT NULL DEFAULT FALSE,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    CHECK (fully_refunded OR dispute_lost)
);

INSERT INTO commercial_payment_reversals (
    stripe_invoice_id,
    stripe_customer_id,
    stripe_subscription_id,
    fully_refunded,
    dispute_lost
)
SELECT
    stripe_invoice_id,
    stripe_customer_id,
    stripe_subscription_id,
    fully_refunded,
    dispute_lost
FROM commercial_subscription_payments
WHERE fully_refunded OR dispute_lost;
