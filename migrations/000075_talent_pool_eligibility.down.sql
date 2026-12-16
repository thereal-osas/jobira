BEGIN;

DROP INDEX company_talent_pool_eligibility_scan_idx;

ALTER TABLE company_talent_pool
    DROP CONSTRAINT company_talent_pool_eligibility_revision_check,
    DROP COLUMN eligibility_checked_at,
    DROP COLUMN eligibility_revision,
    DROP COLUMN last_subscription_eligible;

COMMIT;