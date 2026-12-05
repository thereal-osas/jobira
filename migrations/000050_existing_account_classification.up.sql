CREATE TABLE public.account_family_migration_evidence (
    user_id BIGINT PRIMARY KEY,
    previous_role TEXT NOT NULL,
    assigned_family TEXT NOT NULL,
    subscription_plan_id BIGINT NOT NULL,
    classified_at TIMESTAMPTZ NOT NULL DEFAULT now()
);

INSERT INTO public.account_family_migration_evidence (
    user_id,
    previous_role,
    assigned_family,
    subscription_plan_id
)
SELECT
    u.id,
    u.role,
    sp.plan_type,
    sp.id
FROM public.users u
JOIN public.user_subscriptions us
    ON us.user_id = u.id
JOIN public.subscription_plans sp
    ON sp.id = us.plan_id
WHERE u.account_family IS NULL
  AND u.role = sp.role_type
  AND us.status IN ('active','trial','trialing','past_due')
  AND (
      (u.role = 'cleaner'
       AND sp.plan_type IN ('solo','duo','small_team'))
      OR
      (u.role = 'client'
       AND sp.plan_type IN ('household','business_client'))
      OR
      (u.role = 'company'
       AND sp.plan_type = 'company')
      OR
      (u.role = 'recruiter'
       AND sp.plan_type = 'recruiter')
  )
  AND NOT EXISTS (
      SELECT 1
      FROM public.companies c
      WHERE c.owner_id = u.id
        AND c.account_type IS DISTINCT FROM sp.plan_type
  );

DO $$
DECLARE
    classified_count INTEGER;
BEGIN
    UPDATE public.users u
    SET account_family = e.assigned_family
    FROM public.account_family_migration_evidence e
    WHERE u.id = e.user_id
      AND u.role = e.previous_role
      AND u.account_family IS NULL;

    GET DIAGNOSTICS classified_count = ROW_COUNT;

    IF classified_count <> (
        SELECT COUNT(*)
        FROM public.account_family_migration_evidence
    ) THEN
        RAISE EXCEPTION 'Account classification count mismatch';
    END IF;
END;
$$;