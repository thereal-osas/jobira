BEGIN;
DROP TRIGGER restricted_identity_truncate_guard
    ON restricted_administrators;

DROP TRIGGER administrative_history_truncate_guard
    ON admin_audit_logs;

DROP TRIGGER administrative_history_guard
    ON admin_audit_logs;

DROP FUNCTION protect_administrative_history();

DROP TRIGGER administrator_account_guard ON users;

DROP FUNCTION protect_administrator_account();


LOCK TABLE restricted_administrators
    IN ACCESS EXCLUSIVE MODE;

DO $$
BEGIN
    IF EXISTS (
        SELECT 1 FROM restricted_administrators
    ) THEN
        RAISE EXCEPTION
            'Restricted administrator records must be preserved';
    END IF;
END;
$$;

DROP TABLE restricted_administrator_permissions;
DROP TABLE restricted_administrators;
DROP FUNCTION protect_restricted_administrator_identity();

COMMIT;