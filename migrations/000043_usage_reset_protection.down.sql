BEGIN;

DROP TRIGGER IF EXISTS
    trg_prevent_lifetime_usage_deletion
ON public.user_usage;

DROP TRIGGER IF EXISTS
    trg_prevent_daily_usage_deletion
ON public.user_daily_access;

DROP TRIGGER IF EXISTS
    trg_prevent_lifetime_usage_truncation
ON public.user_usage;

DROP TRIGGER IF EXISTS
    trg_prevent_daily_usage_truncation
ON public.user_daily_access;

DROP TRIGGER IF EXISTS
    trg_protect_daily_usage_integrity
ON public.user_daily_access;

DROP FUNCTION IF EXISTS
    public.prevent_usage_record_deletion();

DROP FUNCTION IF EXISTS
    public.prevent_usage_truncation();

DROP FUNCTION IF EXISTS
    public.protect_daily_usage_integrity();

ALTER TABLE public.user_usage
DROP CONSTRAINT IF EXISTS
    user_usage_nonnegative_trial_days;

COMMIT;