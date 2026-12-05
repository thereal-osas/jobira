DROP TRIGGER IF EXISTS protect_inactive_plan_cancellation
ON public.user_subscriptions;

DROP FUNCTION IF EXISTS
public.jobira_protect_inactive_plan_cancellation();
