BEGIN;

ALTER TABLE conversations
ADD COLUMN application_id BIGINT UNIQUE
REFERENCES applications(id) ON DELETE RESTRICT;

ALTER TABLE conversations
ALTER COLUMN booking_id DROP NOT NULL;

ALTER TABLE conversations
ADD CONSTRAINT conversations_context_check
CHECK (
    booking_id IS NOT NULL
    OR application_id IS NOT NULL
);

COMMIT;