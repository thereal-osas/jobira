CREATE OR REPLACE FUNCTION public.jobira_protect_inactive_plan_cancellation()
RETURNS trigger
LANGUAGE plpgsql
AS $$
DECLARE
    plan_active BOOLEAN;
BEGIN
    -- Terminal cancellation cannot grant subscription access.
    -- Permit clearing the scheduled deadline only when cancelled.
    IF NEW.status IN ('cancelled', 'canceled')
       AND NEW.cancel_at IS NULL
       AND NEW.user_id IS NOT DISTINCT FROM OLD.user_id
       AND NEW.plan_id IS NOT DISTINCT FROM OLD.plan_id
    THEN
        RETURN NEW;
    END IF;

    IF NEW.plan_id IS NULL THEN
        RETURN NEW;
    END IF;

    SELECT is_active
    INTO plan_active
    FROM public.subscription_plans
    WHERE id = NEW.plan_id
    FOR SHARE;

    IF NOT FOUND THEN
        RETURN NEW;
    END IF;

    IF plan_active IS FALSE
       AND OLD.cancel_at IS NOT NULL
       AND (
           NEW.cancel_at IS NULL
           OR NEW.cancel_at > OLD.cancel_at
       )
    THEN
        RAISE EXCEPTION
            'Inactive subscription cancellation deadline cannot be extended'
            USING ERRCODE = '23514';
    END IF;

    RETURN NEW;
END;
$$;
