BEGIN;

ALTER TABLE users
    DROP CONSTRAINT users_valid_account_status;

ALTER TABLE users
    ADD CONSTRAINT users_valid_account_status
    CHECK (
        account_status IN (
            'active',
            'suspended',
            'closing',
            'closed'
        )
    );

ALTER TABLE users
    ADD COLUMN closure_requested_at TIMESTAMPTZ,
    ADD COLUMN closure_completed_at TIMESTAMPTZ;

ALTER TABLE users
    ADD CONSTRAINT users_closure_state_integrity
    CHECK (
        (
            account_status IN ('active', 'suspended')
            AND closure_requested_at IS NULL
            AND closure_completed_at IS NULL
        )
        OR
        (
            account_status = 'closing'
            AND closure_requested_at IS NOT NULL
            AND closure_completed_at IS NULL
        )
        OR
        (
            account_status = 'closed'
            AND closure_requested_at IS NOT NULL
            AND closure_completed_at IS NOT NULL
            AND closure_completed_at >= closure_requested_at
        )
    );

CREATE FUNCTION protect_account_closure_transition()
RETURNS trigger
LANGUAGE plpgsql
AS $$
BEGIN
    IF TG_OP = 'DELETE' THEN
        IF OLD.account_status IN ('closing', 'closed') THEN
            RAISE EXCEPTION
                'Protected account cannot be physically deleted'
                USING ERRCODE = '23001';
        END IF;

        RETURN OLD;
    END IF;

    IF OLD.account_status = 'closed'
       AND NEW.account_status <> 'closed' THEN
        RAISE EXCEPTION
            'Closed account cannot be reactivated'
            USING ERRCODE = '23001';
    END IF;

    IF OLD.account_status = 'closing'
       AND NEW.account_status NOT IN ('closing', 'closed') THEN
        RAISE EXCEPTION
            'Protected closure cannot be reversed'
            USING ERRCODE = '23001';
    END IF;

    IF OLD.account_status IN ('active', 'suspended')
       AND NEW.account_status = 'closed' THEN
        RAISE EXCEPTION
            'Account must enter controlled closure first'
            USING ERRCODE = '23001';
    END IF;

    IF OLD.closure_requested_at IS NOT NULL
       AND NEW.closure_requested_at
           IS DISTINCT FROM OLD.closure_requested_at THEN
        RAISE EXCEPTION
            'Closure request timestamp is immutable'
            USING ERRCODE = '23001';
    END IF;

    IF OLD.closure_completed_at IS NOT NULL
       AND NEW.closure_completed_at
           IS DISTINCT FROM OLD.closure_completed_at THEN
        RAISE EXCEPTION
            'Closure completion timestamp is immutable'
            USING ERRCODE = '23001';
    END IF;

    RETURN NEW;
END;
$$;

CREATE TRIGGER users_protected_closure_transition
BEFORE UPDATE OR DELETE ON users
FOR EACH ROW
EXECUTE FUNCTION protect_account_closure_transition();

COMMIT;