BEGIN;

CREATE TABLE account_closure_cancellation_evidence (
    stripe_subscription_id TEXT PRIMARY KEY,
    user_id BIGINT NOT NULL REFERENCES users(id),
    stripe_customer_id TEXT NOT NULL,
    provider_status TEXT NOT NULL,
    cancel_at_period_end BOOLEAN NOT NULL,
    cancel_at BIGINT NOT NULL DEFAULT 0,
    verified_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),

    CHECK (stripe_subscription_id ~ '^sub_.+'),
    CHECK (stripe_customer_id ~ '^cus_.+'),
    CHECK (cancel_at >= 0),
    CHECK (
        provider_status IN ('canceled', 'incomplete_expired')
        OR (
            provider_status IN (
                'active', 'trialing', 'past_due',
                'unpaid', 'incomplete', 'paused'
            )
            AND (cancel_at_period_end OR cancel_at > 0)
        )
    )
);

CREATE INDEX account_closure_cancellation_user_idx
ON account_closure_cancellation_evidence(user_id);

COMMIT;