DROP TRIGGER enforce_subscription_account_family
ON public.user_subscriptions;

DROP FUNCTION public.jobira_enforce_subscription_account_family();

ALTER TABLE public.users
DROP CONSTRAINT users_account_role_family_check;