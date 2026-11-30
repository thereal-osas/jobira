BEGIN;

ALTER TABLE job_posting_payments
DROP CONSTRAINT IF EXISTS payg_paid_requires_stripe_evidence;

DROP INDEX IF EXISTS uq_payg_payment_intent;

DROP INDEX IF EXISTS uq_payg_active_payment_per_job;

COMMIT;
