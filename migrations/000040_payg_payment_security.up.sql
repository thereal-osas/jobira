BEGIN;

CREATE UNIQUE INDEX uq_payg_active_payment_per_job
ON job_posting_payments (job_id)
WHERE status IN ('pending', 'paid');

CREATE UNIQUE INDEX uq_payg_payment_intent
ON job_posting_payments (BTRIM(stripe_payment_intent_id))
WHERE NULLIF(BTRIM(stripe_payment_intent_id), '') IS NOT NULL;

ALTER TABLE job_posting_payments
ADD CONSTRAINT payg_paid_requires_stripe_evidence
CHECK (
    status <> 'paid'
    OR (
        NULLIF(BTRIM(stripe_checkout_session_id), '') IS NOT NULL
        AND
        NULLIF(BTRIM(stripe_payment_intent_id), '') IS NOT NULL
    )
);

COMMIT;
