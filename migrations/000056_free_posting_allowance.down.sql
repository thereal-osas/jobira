BEGIN;

ALTER TABLE user_usage
ALTER COLUMN free_job_post_limit SET DEFAULT 5;

-- Preserve individual allowances and usage history.
-- Do not automatically grant additional free posts.

COMMIT;