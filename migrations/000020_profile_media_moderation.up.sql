
ALTER TABLE profile_media
ADD COLUMN moderation_status VARCHAR(20)
    NOT NULL DEFAULT 'pending',
ADD COLUMN moderation_provider VARCHAR(50),
ADD COLUMN moderation_reason TEXT,
ADD COLUMN moderation_score DOUBLE PRECISION,
ADD COLUMN moderated_at TIMESTAMPTZ,
ADD COLUMN moderated_by BIGINT,
ADD COLUMN moderation_attempts INTEGER
    NOT NULL DEFAULT 0,
ADD COLUMN moderation_updated_at TIMESTAMPTZ
    NOT NULL DEFAULT NOW();

ALTER TABLE profile_media
ADD CONSTRAINT profile_media_moderation_status_check
CHECK (
    moderation_status IN (
        'pending',
        'approved',
        'rejected'
    )
);

ALTER TABLE profile_media
ADD CONSTRAINT profile_media_moderation_attempts_check
CHECK (moderation_attempts >= 0);

CREATE INDEX idx_profile_media_moderation_queue
ON profile_media (
    moderation_status,
    moderation_updated_at
)
WHERE moderation_status = 'pending';

CREATE INDEX idx_profile_media_approved_user
ON profile_media (
    owner_user_id,
    media_type
)
WHERE moderation_status = 'approved';

CREATE TABLE profile_media_moderation_events (
    id BIGSERIAL PRIMARY KEY,

    media_id BIGINT NOT NULL
        REFERENCES profile_media(id)
        ON DELETE CASCADE,

    previous_status VARCHAR(20),
    new_status VARCHAR(20) NOT NULL,

    provider VARCHAR(50) NOT NULL,

    reason TEXT,

    score DOUBLE PRECISION,

    reviewed_by BIGINT,

    created_at TIMESTAMPTZ
        NOT NULL DEFAULT NOW(),

    CONSTRAINT profile_media_moderation_events_status_check
    CHECK (
        new_status IN (
            'pending',
            'approved',
            'rejected'
        )
    )
);

CREATE INDEX idx_profile_media_moderation_events_media
ON profile_media_moderation_events (
    media_id,
    created_at DESC
);


