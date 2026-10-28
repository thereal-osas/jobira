DROP INDEX IF EXISTS idx_applications_viewed_at;

ALTER TABLE applications
    DROP COLUMN IF EXISTS viewed_at;
