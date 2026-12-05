BEGIN;

DO $$
BEGIN
    IF EXISTS (
        SELECT 1
        FROM conversations
        WHERE application_id IS NOT NULL
    ) THEN
        RAISE EXCEPTION
            'Cannot remove application conversation history';
    END IF;
END $$;

ALTER TABLE conversations
DROP CONSTRAINT conversations_context_check;

ALTER TABLE conversations
ALTER COLUMN booking_id SET NOT NULL;

ALTER TABLE conversations
DROP COLUMN application_id;

COMMIT;