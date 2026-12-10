BEGIN;

ALTER TABLE user_usage
    ADD COLUMN free_applications_used INTEGER NOT NULL DEFAULT 0,
    ADD COLUMN free_job_posts_used INTEGER NOT NULL DEFAULT 0;

-- Preserve existing allowance consumption conservatively.
-- Historical total activity does not distinguish free from paid usage.

UPDATE user_usage
SET
    free_applications_used = LEAST(
        GREATEST(application_count, 0),
        GREATEST(free_application_limit, 0)
    ),
    free_job_posts_used = LEAST(
        GREATEST(job_post_count, 0),
        GREATEST(free_job_post_limit, 0)
    );

ALTER TABLE user_usage
    ADD CONSTRAINT user_usage_free_applications_nonnegative
        CHECK (free_applications_used >= 0),
    ADD CONSTRAINT user_usage_free_posts_nonnegative
        CHECK (free_job_posts_used >= 0);

COMMIT;