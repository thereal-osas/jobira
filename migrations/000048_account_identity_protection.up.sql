CREATE FUNCTION public.jobira_protect_account_identity()
RETURNS trigger
LANGUAGE plpgsql
SET search_path = pg_catalog, public
AS $$
BEGIN
    IF OLD.account_family IS NOT NULL THEN
        IF NEW.account_family IS DISTINCT FROM OLD.account_family
           OR NEW.role IS DISTINCT FROM OLD.role
        THEN
            RAISE EXCEPTION
                'Established account identity cannot be changed directly'
                USING ERRCODE = '23514';
        END IF;
    END IF;

    IF OLD.account_family IS NULL
       AND NEW.account_family IS NOT NULL
    THEN
        IF OLD.role = 'admin' THEN
            RAISE EXCEPTION
                'Administrator cannot acquire marketplace identity'
                USING ERRCODE = '23514';
        END IF;

        IF OLD.role <> 'user'
           AND NEW.role IS DISTINCT FROM OLD.role
        THEN
            RAISE EXCEPTION
                'Legacy account role cannot be changed during classification'
                USING ERRCODE = '23514';
        END IF;

        IF EXISTS (
            SELECT 1
            FROM public.user_subscriptions us
            LEFT JOIN public.subscription_plans sp
                ON sp.id = us.plan_id
            WHERE us.user_id = OLD.id
              AND us.status IN (
                  'active', 'trial', 'trialing', 'past_due'
              )
              AND (
                  sp.id IS NULL
                  OR sp.role_type IS DISTINCT FROM NEW.role
                  OR sp.plan_type IS DISTINCT FROM NEW.account_family
              )
        ) THEN
            RAISE EXCEPTION
                'Classification conflicts with existing subscription'
                USING ERRCODE = '23514';
        END IF;
    END IF;

    RETURN NEW;
END;
$$;

CREATE TRIGGER protect_account_identity
BEFORE UPDATE OF role, account_family
ON public.users
FOR EACH ROW
EXECUTE FUNCTION public.jobira_protect_account_identity();