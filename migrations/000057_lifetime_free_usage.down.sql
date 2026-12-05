BEGIN;

DO $$
BEGIN
    IF EXISTS (
        SELECT 1
        FROM user_usage
        WHERE free_applications_used > 0
           OR free_job_posts_used > 0
    ) THEN
        RAISE EXCEPTION
            'Cannot remove lifetime allowance consumption history';
    END IF;
END
$$;

ALTER TABLE user_usage
    DROP CONSTRAINT user_usage_free_applications_nonnegative,
    DROP CONSTRAINT user_usage_free_posts_nonnegative,
    DROP COLUMN free_applications_used,
    DROP COLUMN free_job_posts_used;

COMMIT;