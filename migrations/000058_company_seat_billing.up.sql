BEGIN;

CREATE TABLE company_seat_prices (
    billing_interval VARCHAR(16) PRIMARY KEY,
    amount_pence INTEGER NOT NULL,
    currency VARCHAR(3) NOT NULL DEFAULT 'gbp',
    stripe_price_id TEXT UNIQUE,
    is_active BOOLEAN NOT NULL DEFAULT FALSE,

    CHECK (billing_interval IN ('monthly', 'annual')),
    CHECK (currency = 'gbp'),
    CHECK (
        (billing_interval = 'monthly' AND amount_pence = 299)
        OR
        (billing_interval = 'annual' AND amount_pence = 2990)
    ),
    CHECK (
        NOT is_active OR
        NULLIF(BTRIM(stripe_price_id), '') IS NOT NULL
    )
);

INSERT INTO company_seat_prices (
    billing_interval,
    amount_pence
)
VALUES
    ('monthly', 299),
    ('annual', 2990);

CREATE TABLE company_paid_seat_entitlements (
    user_id BIGINT PRIMARY KEY
        REFERENCES users(id) ON DELETE RESTRICT,

    plan_id BIGINT NOT NULL
        REFERENCES subscription_plans(id) ON DELETE RESTRICT,

    stripe_subscription_id TEXT NOT NULL UNIQUE,
    stripe_subscription_item_id TEXT NOT NULL UNIQUE,
    stripe_price_id TEXT NOT NULL,
    stripe_invoice_id TEXT NOT NULL,

    billing_interval VARCHAR(16) NOT NULL
        REFERENCES company_seat_prices(billing_interval),

    quantity INTEGER NOT NULL,
    paid_period_end TIMESTAMPTZ NOT NULL,
    verified_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),

    CHECK (quantity > 0),
    CHECK (BTRIM(stripe_subscription_id) <> ''),
    CHECK (BTRIM(stripe_subscription_item_id) <> ''),
    CHECK (BTRIM(stripe_price_id) <> ''),
    CHECK (BTRIM(stripe_invoice_id) <> '')
);

COMMIT;