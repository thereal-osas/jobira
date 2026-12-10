BEGIN;

DROP TRIGGER IF EXISTS
    trg_protect_usage_trial_integrity
ON public.user_usage;

DROP FUNCTION IF EXISTS
    public.protect_usage_trial_integrity();

ALTER TABLE public.user_usage
DROP CONSTRAINT IF EXISTS
    user_usage_nonnegative_counters;

ALTER TABLE public.user_daily_access
DROP CONSTRAINT IF EXISTS
    user_daily_access_nonnegative_counters;

-- Historical counter corrections are intentionally retained.

COMMIT;