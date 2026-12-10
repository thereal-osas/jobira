CREATE FUNCTION public.jobira_protect_inactive_plan_cancellation()
RETURNS trigger
LANGUAGE plpgsql
AS $$
DECLARE
    plan_active BOOLEAN;
BEGIN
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

CREATE TRIGGER protect_inactive_plan_cancellation
BEFORE UPDATE OF plan_id, cancel_at
ON public.user_subscriptions
FOR EACH ROW
EXECUTE FUNCTION public.jobira_protect_inactive_plan_cancellation();
