ALTER TABLE public.users
ADD CONSTRAINT users_account_role_family_check
CHECK (
    account_family IS NULL
    OR (
        role = 'cleaner'
        AND account_family IN ('solo', 'duo', 'small_team')
    )
    OR (
        role = 'client'
        AND account_family IN ('household', 'business_client')
    )
    OR (
        role = 'company'
        AND account_family = 'company'
    )
    OR (
        role = 'recruiter'
        AND account_family = 'recruiter'
    )
);

CREATE FUNCTION public.jobira_enforce_subscription_account_family()
RETURNS trigger
LANGUAGE plpgsql
SET search_path = pg_catalog, public
AS $$
DECLARE
    account_role TEXT;
    account_family_value TEXT;
    requested_role TEXT;
    requested_family TEXT;
    requested_active BOOLEAN;
BEGIN
    IF TG_OP = 'UPDATE' THEN
        IF NEW.user_id = OLD.user_id
           AND NEW.plan_id IS NOT DISTINCT FROM OLD.plan_id
           AND NEW.status IN (
               'cancelled',
               'canceled',
               'expired',
               'past_due',
               'unpaid',
               'incomplete_expired',
               'paused'
           )
        THEN
            RETURN NEW;
        END IF;
    END IF;

    IF NEW.plan_id IS NULL THEN
        IF NEW.status IN ('active', 'trial', 'trialing') THEN
            RAISE EXCEPTION
                'Active subscription requires an account-compatible plan'
                USING ERRCODE = '23514';
        END IF;

        RETURN NEW;
    END IF;

    SELECT u.role, u.account_family
    INTO account_role, account_family_value
    FROM public.users u
    WHERE u.id = NEW.user_id
    FOR SHARE;

    IF NOT FOUND OR account_family_value IS NULL THEN
        RAISE EXCEPTION
            'Subscription account family is not classified'
            USING ERRCODE = '23514';
    END IF;

    SELECT sp.role_type, sp.plan_type, sp.is_active
    INTO requested_role, requested_family, requested_active
    FROM public.subscription_plans sp
    WHERE sp.id = NEW.plan_id
    FOR SHARE;

    IF NOT FOUND
       OR account_role IS DISTINCT FROM requested_role
       OR account_family_value IS DISTINCT FROM requested_family
    THEN
        RAISE EXCEPTION
            'Subscription plan is incompatible with account family'
            USING ERRCODE = '23514';
    END IF;

    IF requested_active IS DISTINCT FROM TRUE THEN
        IF TG_OP = 'INSERT' THEN
            RAISE EXCEPTION
                'Subscription plan is inactive'
                USING ERRCODE = '23514';
        END IF;

        IF NEW.plan_id IS DISTINCT FROM OLD.plan_id
           OR NEW.user_id IS DISTINCT FROM OLD.user_id
           OR OLD.status IS DISTINCT FROM 'active'
           OR NEW.status IS DISTINCT FROM 'active'
        THEN
            RAISE EXCEPTION
                'Inactive subscription plan cannot grant new access'
                USING ERRCODE = '23514';
        END IF;
    END IF;

    RETURN NEW;
END;
$$;

CREATE TRIGGER enforce_subscription_account_family
BEFORE INSERT OR UPDATE OF
    user_id,
    plan_id,
    status,
    current_period_start,
    current_period_end
ON public.user_subscriptions
FOR EACH ROW
EXECUTE FUNCTION public.jobira_enforce_subscription_account_family();