-- Migration 000011 created "Cleaning Company Monthly" by updating an
-- existing row with ID 3, so a fresh database never gets that plan.
-- Insert it only when no active monthly company plan exists. On databases
-- where 000011 converted ID 3 this is a no-op.

INSERT INTO subscription_plans (
    name,
    role_type,
    plan_type,
    price_pence,
    billing_interval,
    application_limit,
    job_post_limit,
    cleaner_seat_limit,
    posting_included,
    analytics_enabled,
    team_management,
    recruitment_tools,
    domestic_only,
    job_pulse_enabled,
    rebooking_enabled,
    my_cleaners_enabled,
    company_profile,
    shared_team_profile,
    applicant_management,
    included_permanent_seats,
    extra_permanent_seat_price_pence,
    is_active,
    created_at,
    updated_at
)
SELECT
    'Cleaning Company Monthly',
    'company',
    'company',
    2500,
    'monthly',
    999999,
    999999,
    3,
    TRUE,
    TRUE,
    TRUE,
    FALSE,
    FALSE,
    TRUE,
    TRUE,
    FALSE,
    TRUE,
    TRUE,
    TRUE,
    3,
    299,
    TRUE,
    NOW(),
    NOW()
WHERE NOT EXISTS (
    SELECT 1
    FROM subscription_plans
    WHERE plan_type = 'company'
      AND billing_interval = 'monthly'
      AND is_active = TRUE
);
