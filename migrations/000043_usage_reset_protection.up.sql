BEGIN;

-- Prevent direct removal of usage while its account exists.
-- Preserve foreign-key cascades after legitimate account deletion.

CREATE FUNCTION public.prevent_usage_record_deletion()
RETURNS trigger
LANGUAGE plpgsql
AS $$
BEGIN
    IF EXISTS (
        SELECT 1
        FROM public.users
        WHERE id = OLD.user_id
    ) THEN
        RAISE EXCEPTION
            'Usage records cannot be deleted while the account exists'
            USING ERRCODE = '23514';
    END IF;

    RETURN OLD;
END;
$$;

CREATE TRIGGER trg_prevent_lifetime_usage_deletion
BEFORE DELETE ON public.user_usage
FOR EACH ROW
EXECUTE FUNCTION public.prevent_usage_record_deletion();

CREATE TRIGGER trg_prevent_daily_usage_deletion
BEFORE DELETE ON public.user_daily_access
FOR EACH ROW
EXECUTE FUNCTION public.prevent_usage_record_deletion();

-- Prevent bulk usage resets.

CREATE FUNCTION public.prevent_usage_truncation()
RETURNS trigger
LANGUAGE plpgsql
AS $$
BEGIN
    RAISE EXCEPTION
        'Usage tables cannot be truncated'
        USING ERRCODE = '23514';

    RETURN NULL;
END;
$$;

CREATE TRIGGER trg_prevent_lifetime_usage_truncation
BEFORE TRUNCATE ON public.user_usage
FOR EACH STATEMENT
EXECUTE FUNCTION public.prevent_usage_truncation();

CREATE TRIGGER trg_prevent_daily_usage_truncation
BEFORE TRUNCATE ON public.user_daily_access
FOR EACH STATEMENT
EXECUTE FUNCTION public.prevent_usage_truncation();

-- Prevent daily allowance resets through updates.

CREATE FUNCTION public.protect_daily_usage_integrity()
RETURNS trigger
LANGUAGE plpgsql
AS $$
BEGIN
    IF NEW.user_id IS DISTINCT FROM OLD.user_id THEN
        RAISE EXCEPTION
            'Daily usage ownership cannot be changed'
            USING ERRCODE = '23514';
    END IF;

    IF NEW.access_date IS DISTINCT FROM OLD.access_date THEN
        RAISE EXCEPTION
            'Existing daily usage date cannot be changed'
            USING ERRCODE = '23514';
    END IF;

    IF NEW.applications_today < OLD.applications_today
        OR NEW.jobs_posted_today < OLD.jobs_posted_today THEN

        RAISE EXCEPTION
            'Daily usage counters cannot be reduced'
            USING ERRCODE = '23514';
    END IF;

    RETURN NEW;
END;
$$;

CREATE TRIGGER trg_protect_daily_usage_integrity
BEFORE UPDATE ON public.user_daily_access
FOR EACH ROW
EXECUTE FUNCTION public.protect_daily_usage_integrity();

ALTER TABLE public.user_usage
ADD CONSTRAINT user_usage_nonnegative_trial_days
CHECK (trial_days >= 0);

COMMIT;