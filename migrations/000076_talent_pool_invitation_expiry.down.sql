BEGIN;

LOCK TABLE company_talent_pool
    IN ACCESS EXCLUSIVE MODE;

DO $$
BEGIN
    IF EXISTS (
        SELECT 1
        FROM company_talent_pool
        WHERE status = 'expired'
           OR seven_day_reminder_at IS NOT NULL
           OR one_day_reminder_at IS NOT NULL
    ) THEN
        RAISE EXCEPTION
            'Cannot roll back populated talent pool expiry history';
    END IF;
END $$;

DROP INDEX company_talent_pool_expiry_scan_idx;

ALTER TABLE company_talent_pool
    DROP CONSTRAINT company_talent_pool_expiry_check,
    DROP CONSTRAINT company_talent_pool_reminder_check,
    DROP CONSTRAINT company_talent_pool_status_check,
    DROP CONSTRAINT company_talent_pool_response_check;

ALTER TABLE company_talent_pool
    ADD CONSTRAINT company_talent_pool_status_check
    CHECK (
        status IN (
            'pending',
            'accepted',
            'declined',
            'withdrawn',
            'removed'
        )
    ),

    ADD CONSTRAINT company_talent_pool_response_check
    CHECK (
        (
            status = 'pending'
            AND responded_at IS NULL
            AND ended_at IS NULL
            AND ended_by IS NULL
        )
        OR (
            status = 'accepted'
            AND responded_at IS NOT NULL
            AND ended_at IS NULL
            AND ended_by IS NULL
        )
        OR (
            status = 'declined'
            AND responded_at IS NOT NULL
            AND ended_at IS NOT NULL
        )
        OR (
            status = 'withdrawn'
            AND responded_at IS NULL
            AND ended_at IS NOT NULL
        )
        OR (
            status = 'removed'
            AND responded_at IS NOT NULL
            AND ended_at IS NOT NULL
        )
    );

ALTER TABLE company_talent_pool
    DROP COLUMN one_day_reminder_at,
    DROP COLUMN seven_day_reminder_at,
    DROP COLUMN expires_at;

COMMIT;
