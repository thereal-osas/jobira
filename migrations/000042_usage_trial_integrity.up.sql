BEGIN;

LOCK TABLE public.applications,
           public.user_usage,
           public.user_daily_access
IN SHARE ROW EXCLUSIVE MODE;

-- Restore usage for accounts with existing applications.
-- Use historical first application instead of a new trial.

INSERT INTO public.user_usage (
    user_id,
    application_count,
    job_post_count,
    free_application_limit,
    free_job_post_limit,
    monetisation_enabled,
    trial_started_at,
    trial_days,
    daily_application_limit,
    daily_job_post_limit,
    free_job_visibility_delay_minutes,
    created_at,
    updated_at
)
SELECT
    a.cleaner_id,
    COUNT(*)::integer,
    0,
    5,
    5,
    true,
    MIN(a.created_at),
    14,
    5,
    5,
    20,
    NOW() AT TIME ZONE 'UTC',
    NOW() AT TIME ZONE 'UTC'
FROM public.applications a
GROUP BY a.cleaner_id
ON CONFLICT (user_id) DO NOTHING;

-- Never reduce an existing historical counter.

UPDATE public.user_usage uu
SET
    application_count = h.application_count,
    updated_at = NOW() AT TIME ZONE 'UTC'
FROM (
    SELECT
        cleaner_id,
        COUNT(*)::integer AS application_count
    FROM public.applications
    GROUP BY cleaner_id
) h
WHERE uu.user_id = h.cleaner_id
AND uu.application_count < h.application_count;

-- Reconcile daily application history.

INSERT INTO public.user_daily_access (
    user_id,
    access_date,
    applications_today,
    jobs_posted_today,
    created_at,
    updated_at
)
SELECT
    cleaner_id,
    created_at::date,
    COUNT(*)::integer,
    0,
    NOW() AT TIME ZONE 'UTC',
    NOW() AT TIME ZONE 'UTC'
FROM public.applications
GROUP BY cleaner_id, created_at::date
ON CONFLICT (user_id, access_date)
DO UPDATE SET
    applications_today = GREATEST(
        user_daily_access.applications_today,
        EXCLUDED.applications_today
    ),
    updated_at = EXCLUDED.updated_at
WHERE user_daily_access.applications_today
    < EXCLUDED.applications_today;

-- Reject invalid lifetime counters.

ALTER TABLE public.user_usage
ADD CONSTRAINT user_usage_nonnegative_counters
CHECK (
    application_count >= 0
    AND job_post_count >= 0
);

-- Reject invalid daily counters.

ALTER TABLE public.user_daily_access
ADD CONSTRAINT user_daily_access_nonnegative_counters
CHECK (
    applications_today >= 0
    AND jobs_posted_today >= 0
);

-- Protect existing trial dates and lifetime usage.

CREATE FUNCTION public.protect_usage_trial_integrity()
RETURNS trigger
LANGUAGE plpgsql
AS $$
BEGIN
    IF NEW.user_id IS DISTINCT FROM OLD.user_id THEN
        RAISE EXCEPTION
            'Usage account ownership cannot be changed'
            USING ERRCODE = '23514';
    END IF;

    IF NEW.trial_started_at
        IS DISTINCT FROM OLD.trial_started_at THEN

        RAISE EXCEPTION
            'Existing trial start cannot be reset'
            USING ERRCODE = '23514';
    END IF;

    IF NEW.trial_days > OLD.trial_days THEN
        RAISE EXCEPTION
            'Existing trial duration cannot be extended'
            USING ERRCODE = '23514';
    END IF;

    IF OLD.trial_ends_at IS NOT NULL
        AND (
            NEW.trial_ends_at IS NULL
            OR NEW.trial_ends_at > OLD.trial_ends_at
        ) THEN

        RAISE EXCEPTION
            'Existing trial expiry cannot be extended'
            USING ERRCODE = '23514';
    END IF;

    IF NEW.application_count < OLD.application_count
        OR NEW.job_post_count < OLD.job_post_count THEN

        RAISE EXCEPTION
            'Lifetime usage counters cannot be reduced'
            USING ERRCODE = '23514';
    END IF;

    RETURN NEW;
END;
$$;

CREATE TRIGGER trg_protect_usage_trial_integrity
BEFORE UPDATE ON public.user_usage
FOR EACH ROW
EXECUTE FUNCTION public.protect_usage_trial_integrity();

COMMIT;