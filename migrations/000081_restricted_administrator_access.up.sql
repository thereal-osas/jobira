BEGIN;

CREATE TABLE restricted_administrators (
    user_id BIGINT PRIMARY KEY
        REFERENCES users(id) ON DELETE RESTRICT,

    created_by BIGINT NOT NULL
        REFERENCES users(id) ON DELETE RESTRICT,

    enabled BOOLEAN NOT NULL DEFAULT FALSE,

    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),

    CONSTRAINT restricted_admin_distinct_creator
        CHECK (user_id <> created_by)
);

CREATE TABLE restricted_administrator_permissions (
    user_id BIGINT NOT NULL
        REFERENCES restricted_administrators(user_id)
        ON DELETE CASCADE,

    permission TEXT NOT NULL,

    PRIMARY KEY (user_id, permission),

    CONSTRAINT restricted_admin_known_permission
        CHECK (permission IN (
            'users.read',
            'users.moderate',
            'jobs.read',
            'jobs.moderate',
            'applications.read',
            'applications.moderate',
            'bookings.read',
            'reports.read',
            'reports.moderate',
            'media.moderate',
            'subscriptions.status.read',
            'analytics.operations.read'
        ))
);

CREATE FUNCTION protect_restricted_administrator_identity()
RETURNS TRIGGER
LANGUAGE plpgsql
AS $$
BEGIN
    IF TG_OP = 'DELETE' THEN
        RAISE EXCEPTION
            'Restricted administrator identity must be preserved';
    END IF;

    IF NEW.user_id IS DISTINCT FROM OLD.user_id
       OR NEW.created_by IS DISTINCT FROM OLD.created_by THEN
        RAISE EXCEPTION
            'Restricted administrator identity is immutable';
    END IF;

    RETURN NEW;
END;
$$;

CREATE TRIGGER restricted_administrator_identity_guard
BEFORE UPDATE OR DELETE ON restricted_administrators
FOR EACH ROW
EXECUTE FUNCTION protect_restricted_administrator_identity();

CREATE FUNCTION protect_administrator_account()
RETURNS TRIGGER
LANGUAGE plpgsql
AS $$
BEGIN
    IF OLD.role = 'admin' THEN
        IF TG_OP = 'DELETE' THEN
            RAISE EXCEPTION
                'Administrator accounts must be preserved';
        END IF;

        IF NEW.role IS DISTINCT FROM OLD.role
           OR NEW.account_status IS DISTINCT FROM OLD.account_status
           OR NEW.id IS DISTINCT FROM OLD.id THEN
            RAISE EXCEPTION
                'Administrator identity and account status are protected';
        END IF;
    END IF;

    IF TG_OP = 'DELETE' THEN
        RETURN OLD;
    END IF;

    RETURN NEW;
END;
$$;

CREATE TRIGGER administrator_account_guard
BEFORE UPDATE OR DELETE ON users
FOR EACH ROW
EXECUTE FUNCTION protect_administrator_account();

CREATE FUNCTION protect_administrative_history()
RETURNS TRIGGER
LANGUAGE plpgsql
AS $$
BEGIN
    RAISE EXCEPTION
        'Administrative security history must be preserved';
END;
$$;

CREATE TRIGGER administrative_history_guard
BEFORE UPDATE OR DELETE ON admin_audit_logs
FOR EACH ROW
EXECUTE FUNCTION protect_administrative_history();

CREATE TRIGGER administrative_history_truncate_guard
BEFORE TRUNCATE ON admin_audit_logs
FOR EACH STATEMENT
EXECUTE FUNCTION protect_administrative_history();

CREATE TRIGGER restricted_identity_truncate_guard
BEFORE TRUNCATE ON restricted_administrators
FOR EACH STATEMENT
EXECUTE FUNCTION protect_administrative_history();

COMMIT;