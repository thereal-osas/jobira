CREATE TABLE professional_passport_entries (
    id BIGSERIAL PRIMARY KEY,
    user_id BIGINT NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    entry_type TEXT NOT NULL CHECK (
        entry_type IN ('employment', 'skill', 'qualification')
    ),
    title TEXT NOT NULL CHECK (
        char_length(btrim(title)) BETWEEN 1 AND 150
    ),
    organisation TEXT NOT NULL DEFAULT '' CHECK (
        char_length(organisation) <= 150
    ),
    description TEXT NOT NULL DEFAULT '' CHECK (
        char_length(description) <= 2000
    ),
    started_on DATE,
    ended_on DATE,
    is_current BOOLEAN NOT NULL DEFAULT FALSE,
    is_visible BOOLEAN NOT NULL DEFAULT FALSE,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    CHECK (
        ended_on IS NULL OR
        (started_on IS NOT NULL AND ended_on >= started_on)
    ),
    CHECK (
        NOT is_current OR
        (started_on IS NOT NULL AND ended_on IS NULL)
    )
);

CREATE INDEX professional_passport_user_idx
ON professional_passport_entries (user_id, entry_type, id);
