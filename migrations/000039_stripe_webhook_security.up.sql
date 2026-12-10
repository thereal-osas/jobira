BEGIN;

CREATE TABLE stripe_webhook_events (
    stripe_event_id TEXT PRIMARY KEY,
    event_type TEXT NOT NULL,
    status TEXT NOT NULL DEFAULT 'processing',
    attempt_count INTEGER NOT NULL DEFAULT 1,
    processing_token TEXT,
    processing_started_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    processed_at TIMESTAMPTZ,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),

    CONSTRAINT stripe_webhook_event_id_valid
        CHECK (BTRIM(stripe_event_id) <> ''),

    CONSTRAINT stripe_webhook_event_type_valid
        CHECK (BTRIM(event_type) <> ''),

    CONSTRAINT stripe_webhook_event_status_valid
        CHECK (status IN ('processing', 'processed', 'failed')),

    CONSTRAINT stripe_webhook_event_attempt_count_valid
        CHECK (attempt_count > 0),

    CONSTRAINT stripe_webhook_event_processed_valid
        CHECK (
            (status = 'processed' AND processed_at IS NOT NULL)
            OR
            (status <> 'processed' AND processed_at IS NULL)
        )
);

CREATE INDEX idx_stripe_webhook_events_status
    ON stripe_webhook_events(status, processing_started_at);

CREATE UNIQUE INDEX uq_billing_checkout_stripe_subscription
    ON billing_checkout_sessions(stripe_subscription_id)
    WHERE NULLIF(BTRIM(stripe_subscription_id), '') IS NOT NULL;

CREATE UNIQUE INDEX uq_user_subscriptions_stripe_subscription
    ON user_subscriptions(stripe_subscription_id)
    WHERE NULLIF(BTRIM(stripe_subscription_id), '') IS NOT NULL;

COMMIT;