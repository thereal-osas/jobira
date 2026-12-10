CREATE TABLE passport_experience_verifications (
    id BIGSERIAL PRIMARY KEY,
    user_id BIGINT NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    claimed_years INTEGER NOT NULL CHECK (claimed_years BETWEEN 1 AND 80),
    verified_years INTEGER NOT NULL DEFAULT 0,
    evidence_summary TEXT NOT NULL CHECK (
        char_length(btrim(evidence_summary)) BETWEEN 1 AND 2000
    ),
    status TEXT NOT NULL DEFAULT 'pending' CHECK (
        status IN ('pending','verified','rejected','revoked')
    ),
    reviewed_by BIGINT REFERENCES users(id) ON DELETE RESTRICT,
    reviewed_at TIMESTAMPTZ,
    review_reason TEXT NOT NULL DEFAULT '',
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),

    CHECK (verified_years BETWEEN 0 AND claimed_years),
    CHECK (
        (status = 'pending' AND reviewed_by IS NULL AND reviewed_at IS NULL)
        OR
        (status <> 'pending' AND reviewed_by IS NOT NULL AND reviewed_at IS NOT NULL)
    ),
    CHECK (
        (status = 'verified' AND verified_years > 0)
        OR
        (status <> 'verified' AND verified_years = 0)
    ),
    CHECK (reviewed_by IS NULL OR reviewed_by <> user_id)
);

CREATE UNIQUE INDEX passport_experience_active_unique
ON passport_experience_verifications(user_id)
WHERE status IN ('pending','verified');

CREATE TABLE passport_professional_references (
    id BIGSERIAL PRIMARY KEY,
    user_id BIGINT NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    referee_name TEXT NOT NULL CHECK (
        char_length(btrim(referee_name)) BETWEEN 1 AND 150
    ),
    referee_email TEXT NOT NULL CHECK (
        char_length(btrim(referee_email)) BETWEEN 3 AND 254
    ),
    organisation TEXT NOT NULL DEFAULT '',
    relationship TEXT NOT NULL CHECK (
        char_length(btrim(relationship)) BETWEEN 1 AND 150
    ),
    reference_summary TEXT NOT NULL CHECK (
        char_length(btrim(reference_summary)) BETWEEN 1 AND 2000
    ),
    consent_confirmed BOOLEAN NOT NULL CHECK (consent_confirmed),
    status TEXT NOT NULL DEFAULT 'pending' CHECK (
        status IN ('pending','verified','rejected','revoked')
    ),
    is_positive BOOLEAN NOT NULL DEFAULT FALSE,
    reviewed_by BIGINT REFERENCES users(id) ON DELETE RESTRICT,
    reviewed_at TIMESTAMPTZ,
    review_reason TEXT NOT NULL DEFAULT '',
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),

    CHECK (char_length(organisation) <= 150),
    CHECK (NOT is_positive OR status = 'verified'),
    CHECK (
        (status = 'pending' AND reviewed_by IS NULL AND reviewed_at IS NULL)
        OR
        (status <> 'pending' AND reviewed_by IS NOT NULL AND reviewed_at IS NOT NULL)
    ),
    CHECK (reviewed_by IS NULL OR reviewed_by <> user_id)
);

CREATE UNIQUE INDEX passport_reference_active_unique
ON passport_professional_references (
    user_id, lower(btrim(referee_email))
)
WHERE status IN ('pending','verified');

CREATE INDEX passport_reference_review_idx
ON passport_professional_references(status, created_at);

CREATE INDEX passport_experience_review_idx
ON passport_experience_verifications(status, created_at);