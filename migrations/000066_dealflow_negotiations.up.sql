BEGIN;

CREATE TABLE dealflow_negotiations (
    id BIGSERIAL PRIMARY KEY,

    application_id BIGINT NOT NULL UNIQUE
        REFERENCES applications(id) ON DELETE RESTRICT,

    status VARCHAR(20) NOT NULL DEFAULT 'active',

    attempt_count INTEGER NOT NULL DEFAULT 0,

    accepted_attempt INTEGER,

    booking_id BIGINT UNIQUE
        REFERENCES bookings(id) ON DELETE RESTRICT,

    resolved_at TIMESTAMPTZ,

    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),

    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),

    CONSTRAINT dealflow_negotiation_status_check
        CHECK (
            status IN (
                'active',
                'accepted',
                'rejected',
                'cancelled'
            )
        ),

    CONSTRAINT dealflow_attempt_count_check
        CHECK (attempt_count BETWEEN 0 AND 4),

    CONSTRAINT dealflow_resolution_check
        CHECK (
            (status = 'active' AND resolved_at IS NULL)
            OR
            (status <> 'active' AND resolved_at IS NOT NULL)
        ),

    CONSTRAINT dealflow_acceptance_check
        CHECK (
            (
                status = 'accepted'
                AND accepted_attempt IS NOT NULL
                AND accepted_attempt = attempt_count
                AND accepted_attempt BETWEEN 1 AND 4
            )
            OR
            (
                status <> 'accepted'
                AND accepted_attempt IS NULL
            )
        ),

    CONSTRAINT dealflow_booking_state_check
        CHECK (
            booking_id IS NULL
            OR status = 'accepted'
        )
);

CREATE TABLE dealflow_offers (
    id BIGSERIAL PRIMARY KEY,

    negotiation_id BIGINT NOT NULL
        REFERENCES dealflow_negotiations(id)
        ON DELETE RESTRICT,

    attempt_number INTEGER NOT NULL,

    proposed_by BIGINT NOT NULL
        REFERENCES users(id) ON DELETE RESTRICT,

    proposer_side VARCHAR(10) NOT NULL,

    amount_pence BIGINT NOT NULL,

    currency VARCHAR(3) NOT NULL DEFAULT 'GBP',

    rate_type VARCHAR(10) NOT NULL,

    payment_method VARCHAR(20) NOT NULL,

    note TEXT NOT NULL DEFAULT '',

    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),

    CONSTRAINT dealflow_offer_attempt_unique
        UNIQUE (negotiation_id, attempt_number),

    CONSTRAINT dealflow_offer_attempt_check
        CHECK (attempt_number BETWEEN 1 AND 4),

    CONSTRAINT dealflow_offer_side_check
        CHECK (proposer_side IN ('client', 'cleaner')),

    CONSTRAINT dealflow_offer_amount_check
        CHECK (amount_pence > 0),

    CONSTRAINT dealflow_offer_currency_check
        CHECK (currency = 'GBP'),

    CONSTRAINT dealflow_offer_rate_type_check
        CHECK (rate_type IN ('hourly', 'fixed')),

    CONSTRAINT dealflow_offer_payment_method_check
        CHECK (
            payment_method IN (
                'cash',
                'bank_transfer',
                'other_direct'
            )
        ),

    CONSTRAINT dealflow_offer_note_check
        CHECK (CHAR_LENGTH(note) <= 2000)
);

ALTER TABLE dealflow_negotiations
ADD CONSTRAINT dealflow_accepted_offer_fk
FOREIGN KEY (id, accepted_attempt)
REFERENCES dealflow_offers (
    negotiation_id,
    attempt_number
);

CREATE INDEX idx_dealflow_negotiations_active
ON dealflow_negotiations (updated_at)
WHERE status = 'active';

COMMIT;