CREATE TABLE company_talent_pool (
    id BIGSERIAL PRIMARY KEY,

    company_id BIGINT NOT NULL
        REFERENCES companies(id) ON DELETE CASCADE,

    cleaner_id BIGINT NOT NULL
        REFERENCES users(id) ON DELETE CASCADE,

    invited_by BIGINT
        REFERENCES users(id) ON DELETE SET NULL,

    status TEXT NOT NULL DEFAULT 'pending',

    invitation_message TEXT NOT NULL DEFAULT '',

    responded_at TIMESTAMPTZ,
    ended_at TIMESTAMPTZ,

    ended_by BIGINT
        REFERENCES users(id) ON DELETE SET NULL,

    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),

    CONSTRAINT company_talent_pool_status_check
        CHECK (
            status IN (
                'pending',
                'accepted',
                'declined',
                'withdrawn',
                'removed'
            )
        ),

    CONSTRAINT company_talent_pool_message_check
        CHECK (char_length(invitation_message) <= 1000),

    CONSTRAINT company_talent_pool_response_check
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
        ),

    CONSTRAINT company_talent_pool_self_invite_check
        CHECK (
            invited_by IS NULL
            OR invited_by <> cleaner_id
        )
);

CREATE UNIQUE INDEX company_talent_pool_active_unique
ON company_talent_pool (company_id, cleaner_id)
WHERE status IN ('pending', 'accepted');

CREATE INDEX company_talent_pool_company_status_idx
ON company_talent_pool (company_id, status, id DESC);

CREATE INDEX company_talent_pool_cleaner_status_idx
ON company_talent_pool (cleaner_id, status, id DESC);