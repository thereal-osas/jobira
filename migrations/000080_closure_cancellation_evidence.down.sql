BEGIN;

DO $$
BEGIN
    IF EXISTS (
        SELECT 1 FROM account_closure_cancellation_evidence
    ) THEN
        RAISE EXCEPTION
            'Protected cancellation evidence exists';
    END IF;
END;
$$;

DROP TABLE account_closure_cancellation_evidence;

COMMIT;