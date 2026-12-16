CREATE TABLE IF NOT EXISTS waitlist_signups (
    id BIGSERIAL PRIMARY KEY,
    email VARCHAR(255) NOT NULL,
    full_name VARCHAR(255) NOT NULL DEFAULT '',
    role VARCHAR(20) NOT NULL,
    postcode VARCHAR(10) NOT NULL DEFAULT '',
    referral_code VARCHAR(16) NOT NULL,
    referred_by_id BIGINT REFERENCES waitlist_signups(id) ON DELETE SET NULL,
    source VARCHAR(100) NOT NULL DEFAULT '',
    marketing_consent BOOLEAN NOT NULL DEFAULT FALSE,
    created_at TIMESTAMP NOT NULL DEFAULT NOW(),

    CONSTRAINT waitlist_signups_role_check
        CHECK (role IN ('client', 'cleaner', 'company'))
);

CREATE UNIQUE INDEX IF NOT EXISTS idx_waitlist_signups_email
    ON waitlist_signups (LOWER(email));

CREATE UNIQUE INDEX IF NOT EXISTS idx_waitlist_signups_referral_code
    ON waitlist_signups (referral_code);

CREATE INDEX IF NOT EXISTS idx_waitlist_signups_referred_by
    ON waitlist_signups (referred_by_id);
