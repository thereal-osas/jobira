
-- Batch 19D: Persistent XP Ledger

CREATE TABLE xp_ledger (
    id BIGSERIAL PRIMARY KEY,

    actor_type VARCHAR(20) NOT NULL
        CHECK (actor_type IN ('cleaner', 'company')),

    actor_id BIGINT NOT NULL
        CHECK (actor_id > 0),

    event_code VARCHAR(100) NOT NULL,

    source_key VARCHAR(200) NOT NULL,

    points INTEGER NOT NULL
        CHECK (points > 0),

    awarded_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),

    CONSTRAINT xp_ledger_unique_reward
        UNIQUE (
            actor_type,
            actor_id,
            event_code,
            source_key
        )
);

CREATE TABLE xp_balances (
    actor_type VARCHAR(20) NOT NULL
        CHECK (actor_type IN ('cleaner', 'company')),

    actor_id BIGINT NOT NULL
        CHECK (actor_id > 0),

    total_xp BIGINT NOT NULL DEFAULT 0
        CHECK (total_xp >= 0),

    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),

    PRIMARY KEY (actor_type, actor_id)
);

CREATE INDEX idx_xp_ledger_actor
    ON xp_ledger (
        actor_type,
        actor_id,
        awarded_at DESC
    );
