BEGIN;

ALTER TABLE user_usage
ALTER COLUMN free_job_post_limit SET DEFAULT 2;

UPDATE user_usage
SET free_job_post_limit = 2
WHERE free_job_post_limit = 5;

COMMIT;