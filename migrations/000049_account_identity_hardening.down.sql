DROP TRIGGER protect_inactive_plan_period
ON public.user_subscriptions;

DROP FUNCTION public.jobira_protect_inactive_plan_period();

DROP TRIGGER protect_legacy_role
ON public.users;

DROP FUNCTION public.jobira_protect_legacy_role();

DROP TRIGGER protect_plan_identity
ON public.subscription_plans;

DROP FUNCTION public.jobira_protect_plan_identity();