CREATE FUNCTION public.jobira_protect_plan_identity()
RETURNS trigger
LANGUAGE plpgsql
SET search_path = pg_catalog, public
AS $$
BEGIN
    IF NEW.role_type IS DISTINCT FROM OLD.role_type
       OR NEW.plan_type IS DISTINCT FROM OLD.plan_type
    THEN
        RAISE EXCEPTION
            'Subscription plan identity cannot be changed directly'
            USING ERRCODE = '23514';
    END IF;

    RETURN NEW;
END;
$$;

CREATE TRIGGER protect_plan_identity
BEFORE UPDATE OF role_type, plan_type
ON public.subscription_plans
FOR EACH ROW
EXECUTE FUNCTION public.jobira_protect_plan_identity();

CREATE FUNCTION public.jobira_protect_legacy_role()
RETURNS trigger
LANGUAGE plpgsql
SET search_path = pg_catalog, public
AS $$
BEGIN
    IF OLD.account_family IS NULL
       AND NEW.role IS DISTINCT FROM OLD.role
    THEN
        IF OLD.role IS DISTINCT FROM 'user'
           OR NEW.account_family IS NULL
        THEN
            RAISE EXCEPTION
                'Unauthorised legacy account role change'
                USING ERRCODE = '23514';
        END IF;
    END IF;

    RETURN NEW;
END;
$$;

CREATE TRIGGER protect_legacy_role
BEFORE UPDATE OF role, account_family
ON public.users
FOR EACH ROW
EXECUTE FUNCTION public.jobira_protect_legacy_role();

CREATE FUNCTION public.jobira_protect_inactive_plan_period()
RETURNS trigger
LANGUAGE plpgsql
SET search_path = pg_catalog, public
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

    IF plan_active IS DISTINCT FROM TRUE THEN
        IF NEW.current_period_end IS NOT NULL
           AND (
               OLD.current_period_end IS NULL
               OR NEW.current_period_end > OLD.current_period_end
           )
        THEN
            RAISE EXCEPTION
                'Inactive plan cannot extend subscription access'
                USING ERRCODE = '23514';
        END IF;

        IF NEW.trial_ends_at IS NOT NULL
           AND (
               OLD.trial_ends_at IS NULL
               OR NEW.trial_ends_at > OLD.trial_ends_at
           )
        THEN
            RAISE EXCEPTION
                'Inactive plan cannot extend trial access'
                USING ERRCODE = '23514';
        END IF;
    END IF;

    RETURN NEW;
END;
$$;

CREATE TRIGGER protect_inactive_plan_period
BEFORE UPDATE OF
    plan_id,
    current_period_end,
    trial_ends_at
ON public.user_subscriptions
FOR EACH ROW
EXECUTE FUNCTION public.jobira_protect_inactive_plan_period();