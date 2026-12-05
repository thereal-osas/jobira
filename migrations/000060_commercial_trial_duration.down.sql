BEGIN;

DROP TRIGGER enforce_commercial_trial_duration
ON public.user_usage;

DROP FUNCTION public.enforce_commercial_trial_duration();

ALTER TABLE public.user_usage
    ALTER COLUMN trial_days SET DEFAULT 14;

COMMIT;