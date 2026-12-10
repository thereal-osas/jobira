CREATE TABLE company_seat_purchases (
    request_id TEXT PRIMARY KEY,
    user_id BIGINT NOT NULL REFERENCES users(id),
    plan_id BIGINT NOT NULL REFERENCES subscription_plans(id),
    stripe_customer_id TEXT NOT NULL,
    stripe_subscription_id TEXT NOT NULL,
    stripe_subscription_item_id TEXT NOT NULL DEFAULT '',
    stripe_price_id TEXT NOT NULL,
    stripe_invoice_id TEXT UNIQUE,
    billing_interval VARCHAR(16) NOT NULL
        REFERENCES company_seat_prices(billing_interval),
    previous_quantity INTEGER NOT NULL,
    requested_quantity INTEGER NOT NULL,
    unit_amount_pence INTEGER NOT NULL,
    paid_period_end TIMESTAMPTZ NOT NULL,
    proration_at TIMESTAMPTZ NOT NULL,
    status VARCHAR(24) NOT NULL DEFAULT 'prepared',
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),

    CHECK (length(trim(request_id)) BETWEEN 1 AND 128),
    CHECK (length(trim(stripe_customer_id)) > 0),
    CHECK (length(trim(stripe_subscription_id)) > 0),
    CHECK (length(trim(stripe_price_id)) > 0),
    CHECK (previous_quantity >= 0),
    CHECK (requested_quantity > previous_quantity),
    CHECK (requested_quantity <= 2147483643),
    CHECK (proration_at < paid_period_end),
    CHECK (
        (billing_interval = 'monthly' AND unit_amount_pence = 299)
        OR
        (billing_interval = 'annual' AND unit_amount_pence = 2990)
    ),
    CHECK (
        status IN (
            'prepared',
            'submitted',
            'payment_pending',
            'paid',
            'failed',
            'expired'
        )
    ),
    CHECK (
        status NOT IN ('submitted', 'payment_pending', 'paid')
        OR stripe_invoice_id IS NOT NULL
    )
);

CREATE UNIQUE INDEX company_seat_one_pending_purchase
ON company_seat_purchases(user_id)
WHERE status IN (
    'prepared',
    'submitted',
    'payment_pending'
);

CREATE INDEX company_seat_purchase_subscription_idx
ON company_seat_purchases(stripe_subscription_id);