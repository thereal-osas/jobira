CREATE TABLE passport_portfolio_projects (
    id BIGSERIAL PRIMARY KEY,
    user_id BIGINT NOT NULL REFERENCES users(id) ON DELETE CASCADE,

    title TEXT NOT NULL CHECK (
        char_length(btrim(title)) BETWEEN 1 AND 150
    ),

    description TEXT NOT NULL DEFAULT '' CHECK (
        char_length(description) <= 2000
    ),

    evidence_summary TEXT NOT NULL DEFAULT '' CHECK (
        char_length(evidence_summary) <= 2000
    ),

    permission_confirmed BOOLEAN NOT NULL CHECK (
        permission_confirmed
    ),

    classification TEXT NOT NULL CHECK (
        classification IN ('professional_work', 'ai_promotion')
    ),

    status TEXT NOT NULL DEFAULT 'pending' CHECK (
        status IN (
            'pending',
            'verified',
            'promotional_only',
            'rejected',
            'revoked'
        )
    ),

    reviewed_by BIGINT REFERENCES users(id) ON DELETE RESTRICT,
    reviewed_at TIMESTAMPTZ,
    review_reason TEXT NOT NULL DEFAULT '',

    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),

    CHECK (
        classification <> 'professional_work'
        OR char_length(btrim(evidence_summary)) > 0
    ),

    CHECK (
        status <> 'verified'
        OR classification = 'professional_work'
    ),

    CHECK (
        status <> 'promotional_only'
        OR classification = 'ai_promotion'
    ),

    CHECK (
        (
            status = 'pending'
            AND reviewed_by IS NULL
            AND reviewed_at IS NULL
        )
        OR
        (
            status <> 'pending'
            AND reviewed_by IS NOT NULL
            AND reviewed_at IS NOT NULL
            AND char_length(btrim(review_reason)) BETWEEN 1 AND 2000
        )
    ),

    CHECK (
        reviewed_by IS NULL OR reviewed_by <> user_id
    ),

    UNIQUE (id, classification)
);

CREATE TABLE passport_portfolio_media (
    id BIGSERIAL PRIMARY KEY,

    project_id BIGINT NOT NULL,

    media_id BIGINT NOT NULL UNIQUE
        REFERENCES profile_media(id) ON DELETE RESTRICT,

    classification TEXT NOT NULL,

    format TEXT NOT NULL CHECK (
        format IN ('photo', 'video')
    ),

    duration_seconds INTEGER NOT NULL DEFAULT 0,

    ai_usage TEXT NOT NULL CHECK (
        ai_usage IN (
            'none',
            'assisted_editing',
            'generated'
        )
    ),

    metadata_verified_at TIMESTAMPTZ,

    content_sha256 TEXT NOT NULL CHECK (
        content_sha256 ~ '^[0-9a-f]{64}$'
    ),

    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),

    FOREIGN KEY (project_id, classification)
        REFERENCES passport_portfolio_projects(id, classification)
        ON DELETE CASCADE,

    CHECK (
        (format = 'photo' AND duration_seconds = 0)
        OR
        (format = 'video' AND duration_seconds BETWEEN 1 AND 60)
    ),

    CHECK (
        (
            classification = 'professional_work'
            AND ai_usage IN ('none', 'assisted_editing')
        )
        OR
        (
            classification = 'ai_promotion'
            AND ai_usage = 'generated'
        )
    ),

    UNIQUE (project_id, content_sha256)
);

CREATE INDEX passport_portfolio_owner_idx
ON passport_portfolio_projects(user_id, status);

CREATE INDEX passport_portfolio_review_idx
ON passport_portfolio_projects(status, created_at);

CREATE INDEX passport_portfolio_media_project_idx
ON passport_portfolio_media(project_id, format);

CREATE INDEX passport_portfolio_media_hash_idx
ON passport_portfolio_media(content_sha256);

CREATE TABLE passport_portfolio_review_events (
    id BIGSERIAL PRIMARY KEY,

    project_id BIGINT NOT NULL
        REFERENCES passport_portfolio_projects(id)
        ON DELETE CASCADE,

    reviewer_id BIGINT NOT NULL
        REFERENCES users(id)
        ON DELETE RESTRICT,

    previous_status TEXT NOT NULL,

    new_status TEXT NOT NULL CHECK (
        new_status IN (
            'verified',
            'promotional_only',
            'rejected',
            'revoked'
        )
    ),

    reason TEXT NOT NULL CHECK (
        char_length(btrim(reason)) BETWEEN 1 AND 2000
    ),

    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),

    CHECK (
        (
            previous_status = 'pending'
            AND new_status IN (
                'verified',
                'promotional_only',
                'rejected'
            )
        )
        OR
        (
            previous_status IN (
                'verified',
                'promotional_only'
            )
            AND new_status = 'revoked'
        )
    )
);

CREATE INDEX passport_portfolio_review_events_idx
ON passport_portfolio_review_events(project_id, id);