BEGIN;

ALTER TABLE public.user_usage
    ALTER COLUMN trial_days SET DEFAULT 10;

CREATE OR REPLACE FUNCTION public.enforce_commercial_trial_duration()
RETURNS trigger
LANGUAGE plpgsql
AS $$
BEGIN
    IF NEW.trial_days > 10 THEN
        RAISE EXCEPTION
            'Commercial trial duration cannot exceed ten days'
            USING ERRCODE = '23514';
    END IF;

    RETURN NEW;
END;
$$;

CREATE TRIGGER enforce_commercial_trial_duration
BEFORE INSERT OR UPDATE OF trial_days
ON public.user_usage
FOR EACH ROW
EXECUTE FUNCTION public.enforce_commercial_trial_duration();

COMMIT;