CREATE TABLE passport_historical_xp (
    user_id BIGINT PRIMARY KEY
        REFERENCES users(id) ON DELETE CASCADE,

    experience_xp INTEGER NOT NULL DEFAULT 0
        CHECK (experience_xp BETWEEN 0 AND 5),

    references_xp INTEGER NOT NULL DEFAULT 0
        CHECK (references_xp BETWEEN 0 AND 5),

    portfolio_xp INTEGER NOT NULL DEFAULT 0
        CHECK (portfolio_xp BETWEEN 0 AND 5),

    total_xp INTEGER GENERATED ALWAYS AS (
        experience_xp + references_xp + portfolio_xp
    ) STORED,

    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),

    CHECK (total_xp BETWEEN 0 AND 15)
);

CREATE TABLE passport_historical_xp_events (
    id BIGSERIAL PRIMARY KEY,

    user_id BIGINT NOT NULL
        REFERENCES users(id) ON DELETE CASCADE,

    previous_xp INTEGER NOT NULL
        CHECK (previous_xp BETWEEN 0 AND 15),

    new_xp INTEGER NOT NULL
        CHECK (new_xp BETWEEN 0 AND 15),

    xp_delta INTEGER GENERATED ALWAYS AS (
        new_xp - previous_xp
    ) STORED,

    reason TEXT NOT NULL
        CHECK (
            char_length(btrim(reason)) BETWEEN 1 AND 2000
        ),

    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),

    CHECK (previous_xp <> new_xp)
);

CREATE INDEX idx_passport_historical_xp_events_user
    ON passport_historical_xp_events(user_id, id DESC);