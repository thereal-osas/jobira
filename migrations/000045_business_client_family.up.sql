ALTER TABLE subscription_plans
    DROP CONSTRAINT subscription_plans_plan_type_check;

ALTER TABLE subscription_plans
    ADD CONSTRAINT subscription_plans_plan_type_check
    CHECK (
        plan_type = ''
        OR plan_type IN (
            'household', 'business_client',
            'solo',
            'duo',
            'small_team',
            'company',
            'recruiter'
        )
    );
