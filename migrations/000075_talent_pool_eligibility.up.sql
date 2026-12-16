BEGIN;

ALTER TABLE company_talent_pool
    ADD COLUMN last_subscription_eligible BOOLEAN,
    ADD COLUMN eligibility_revision BIGINT NOT NULL DEFAULT 0,
    ADD COLUMN eligibility_checked_at TIMESTAMPTZ;

ALTER TABLE company_talent_pool
    ADD CONSTRAINT company_talent_pool_eligibility_revision_check
    CHECK (eligibility_revision >= 0);

CREATE INDEX company_talent_pool_eligibility_scan_idx
    ON company_talent_pool (
        eligibility_checked_at ASC NULLS FIRST,
        id
    )
    WHERE status IN ('pending', 'accepted');

COMMIT;