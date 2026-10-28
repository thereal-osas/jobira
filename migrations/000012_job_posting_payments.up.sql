CREATE TABLE job_posting_payments (
    id BIGSERIAL PRIMARY KEY,

    job_id BIGINT NOT NULL REFERENCES jobs(id) ON DELETE CASCADE,
    user_id BIGINT NOT NULL REFERENCES users(id) ON DELETE CASCADE,

    job_type VARCHAR(50) NOT NULL,
    amount_pence INTEGER NOT NULL,
    currency VARCHAR(3) NOT NULL DEFAULT 'gbp',

    stripe_checkout_session_id VARCHAR(255),
    stripe_payment_intent_id VARCHAR(255),

    status VARCHAR(30) NOT NULL DEFAULT 'pending',

    created_at TIMESTAMP NOT NULL DEFAULT NOW(),
    updated_at TIMESTAMP NOT NULL DEFAULT NOW(),

    CONSTRAINT job_posting_payments_amount_positive
        CHECK (amount_pence > 0),

    CONSTRAINT job_posting_payments_status_valid
        CHECK (
            status IN (
                'pending',
                'paid',
                'failed',
                'cancelled',
                'expired'
            )
        )
);

CREATE INDEX idx_job_posting_payments_job_id
    ON job_posting_payments(job_id);

CREATE INDEX idx_job_posting_payments_user_id
    ON job_posting_payments(user_id);

CREATE INDEX idx_job_posting_payments_status
    ON job_posting_payments(status);

CREATE UNIQUE INDEX idx_job_posting_payments_checkout_session
    ON job_posting_payments(stripe_checkout_session_id)
    WHERE stripe_checkout_session_id IS NOT NULL;