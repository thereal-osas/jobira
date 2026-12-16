BEGIN;

DO $$
BEGIN
    IF EXISTS (
        SELECT 1
        FROM users
        WHERE account_status IN ('closing', 'closed')
    ) THEN
        RAISE EXCEPTION
            'Rollback blocked: protected account history exists';
    END IF;
END;
$$;

DROP TRIGGER users_protected_closure_transition ON users;

DROP FUNCTION protect_account_closure_transition();

ALTER TABLE users
    DROP CONSTRAINT users_closure_state_integrity,
    DROP CONSTRAINT users_valid_account_status,
    DROP COLUMN closure_requested_at,
    DROP COLUMN closure_completed_at;

ALTER TABLE users
    ADD CONSTRAINT users_valid_account_status
    CHECK (account_status IN ('active', 'suspended'));

COMMIT;