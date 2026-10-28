ALTER TABLE users
    ADD COLUMN account_status TEXT NOT NULL DEFAULT 'active',
    ADD COLUMN suspension_reason TEXT NULL,
    ADD COLUMN suspended_by BIGINT NULL,
    ADD COLUMN suspended_at TIMESTAMP WITHOUT TIME ZONE NULL,
    ADD CONSTRAINT users_valid_account_status
        CHECK (account_status IN ('active', 'suspended')),
    ADD CONSTRAINT users_suspended_by_fkey
        FOREIGN KEY (suspended_by)
        REFERENCES users(id)
        ON DELETE SET NULL;
