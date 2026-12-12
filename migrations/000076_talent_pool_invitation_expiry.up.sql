BEGIN;

ALTER TABLE company_talent_pool
    ADD COLUMN expires_at TIMESTAMPTZ,
    ADD COLUMN seven_day_reminder_at TIMESTAMPTZ,
    ADD COLUMN one_day_reminder_at TIMESTAMPTZ;

UPDATE company_talent_pool
SET expires_at = created_at + INTERVAL '720 hours';

ALTER TABLE company_talent_pool
    ALTER COLUMN expires_at SET NOT NULL,
    ALTER COLUMN expires_at
        SET DEFAULT (NOW() + INTERVAL '720 hours');

ALTER TABLE company_talent_pool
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
            'removed',
            'expired'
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
        OR (
            status = 'expired'
            AND responded_at IS NULL
            AND ended_at IS NOT NULL
            AND ended_at >= expires_at
            AND ended_by IS NULL
        )
    ),

    ADD CONSTRAINT company_talent_pool_expiry_check
    CHECK (
        expires_at > created_at
    ),

    ADD CONSTRAINT company_talent_pool_reminder_check
    CHECK (
        (
            seven_day_reminder_at IS NULL
            OR (
                seven_day_reminder_at >=
                    expires_at - INTERVAL '168 hours'
                AND seven_day_reminder_at < expires_at
            )
        )
        AND (
            one_day_reminder_at IS NULL
            OR (
                one_day_reminder_at >=
                    expires_at - INTERVAL '24 hours'
                AND one_day_reminder_at < expires_at
            )
        )
    );

CREATE INDEX company_talent_pool_expiry_scan_idx
    ON company_talent_pool (expires_at, id)
    WHERE status = 'pending';

COMMIT;
