BEGIN;

-- ============================================================
-- Jobira subscription entitlements
--
-- Adds product-level permissions to subscription_plans and
-- establishes the new monthly + annual pricing structure.
--
-- Existing plan ID 3 is preserved because user_subscriptions
-- currently references it.
-- ============================================================


-- ------------------------------------------------------------
-- 1. Add entitlement columns
-- ------------------------------------------------------------

ALTER TABLE subscription_plans
    ADD COLUMN IF NOT EXISTS plan_type VARCHAR(50) NOT NULL DEFAULT '',
    ADD COLUMN IF NOT EXISTS posting_included BOOLEAN NOT NULL DEFAULT FALSE,
    ADD COLUMN IF NOT EXISTS analytics_enabled BOOLEAN NOT NULL DEFAULT FALSE,
    ADD COLUMN IF NOT EXISTS team_management BOOLEAN NOT NULL DEFAULT FALSE,
    ADD COLUMN IF NOT EXISTS recruitment_tools BOOLEAN NOT NULL DEFAULT FALSE,
    ADD COLUMN IF NOT EXISTS domestic_only BOOLEAN NOT NULL DEFAULT FALSE,
    ADD COLUMN IF NOT EXISTS job_pulse_enabled BOOLEAN NOT NULL DEFAULT FALSE,
    ADD COLUMN IF NOT EXISTS rebooking_enabled BOOLEAN NOT NULL DEFAULT FALSE,
    ADD COLUMN IF NOT EXISTS my_cleaners_enabled BOOLEAN NOT NULL DEFAULT FALSE,
    ADD COLUMN IF NOT EXISTS company_profile BOOLEAN NOT NULL DEFAULT FALSE,
    ADD COLUMN IF NOT EXISTS shared_team_profile BOOLEAN NOT NULL DEFAULT FALSE,
    ADD COLUMN IF NOT EXISTS applicant_management BOOLEAN NOT NULL DEFAULT FALSE,
    ADD COLUMN IF NOT EXISTS included_permanent_seats INTEGER NOT NULL DEFAULT 0,
    ADD COLUMN IF NOT EXISTS extra_permanent_seat_price_pence INTEGER NOT NULL DEFAULT 0;


-- ------------------------------------------------------------
-- 2. Retire legacy plans
--
-- Keep the old rows for history, but deactivate them.
-- ID 3 is preserved and converted into the new company plan.
-- ------------------------------------------------------------

UPDATE subscription_plans
SET
    is_active = FALSE,
    updated_at = NOW()
WHERE id IN (1, 2, 4, 6);


-- ------------------------------------------------------------
-- 3. Convert existing Company Starter ID 3
--
-- User 10 currently references this plan, so the ID is kept.
-- ------------------------------------------------------------

UPDATE subscription_plans
SET
    name = 'Cleaning Company Monthly',
    role_type = 'company',
    plan_type = 'company',
    price_pence = 2500,
    billing_interval = 'monthly',

    application_limit = 999999,
    job_post_limit = 999999,
    cleaner_seat_limit = 3,

    posting_included = TRUE,
    analytics_enabled = TRUE,
    team_management = TRUE,
    recruitment_tools = FALSE,
    domestic_only = FALSE,
    job_pulse_enabled = TRUE,
    rebooking_enabled = TRUE,
    my_cleaners_enabled = FALSE,
    company_profile = TRUE,
    shared_team_profile = TRUE,
    applicant_management = TRUE,

    included_permanent_seats = 3,
    extra_permanent_seat_price_pence = 299,

    is_active = TRUE,
    updated_at = NOW()
WHERE id = 3;


-- ------------------------------------------------------------
-- 4. Household
--
-- Monthly: £9.99
-- Annual:  £99.90
--
-- Personal/domestic use.
-- ------------------------------------------------------------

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
VALUES
(
    'Household Monthly',
    'client',
    'household',
    999,
    'monthly',
    0,
    999999,
    0,
    TRUE,
    TRUE,
    FALSE,
    FALSE,
    TRUE,
    FALSE,
    TRUE,
    TRUE,
    FALSE,
    FALSE,
    TRUE,
    0,
    0,
    TRUE,
    NOW(),
    NOW()
),
(
    'Household Annual',
    'client',
    'household',
    9990,
    'annual',
    0,
    999999,
    0,
    TRUE,
    TRUE,
    FALSE,
    FALSE,
    TRUE,
    FALSE,
    TRUE,
    TRUE,
    FALSE,
    FALSE,
    TRUE,
    0,
    0,
    TRUE,
    NOW(),
    NOW()
);


-- ------------------------------------------------------------
-- 5. Solo
--
-- Monthly: £17.99
-- Annual:  £179.90
-- ------------------------------------------------------------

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
VALUES
(
    'Solo Monthly',
    'cleaner',
    'solo',
    1799,
    'monthly',
    999999,
    999999,
    1,
    TRUE,
    TRUE,
    FALSE,
    FALSE,
    FALSE,
    TRUE,
    TRUE,
    FALSE,
    FALSE,
    FALSE,
    FALSE,
    1,
    0,
    TRUE,
    NOW(),
    NOW()
),
(
    'Solo Annual',
    'cleaner',
    'solo',
    17990,
    'annual',
    999999,
    999999,
    1,
    TRUE,
    TRUE,
    FALSE,
    FALSE,
    FALSE,
    TRUE,
    TRUE,
    FALSE,
    FALSE,
    FALSE,
    FALSE,
    1,
    0,
    TRUE,
    NOW(),
    NOW()
);


-- ------------------------------------------------------------
-- 6. Duo
--
-- Two verified professionals operating as one shared team.
--
-- Monthly: £15
-- Annual:  £150
-- ------------------------------------------------------------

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
VALUES
(
    'Duo Monthly',
    'cleaner',
    'duo',
    1500,
    'monthly',
    999999,
    999999,
    2,
    TRUE,
    TRUE,
    TRUE,
    FALSE,
    FALSE,
    TRUE,
    TRUE,
    FALSE,
    FALSE,
    TRUE,
    FALSE,
    2,
    0,
    TRUE,
    NOW(),
    NOW()
),
(
    'Duo Annual',
    'cleaner',
    'duo',
    15000,
    'annual',
    999999,
    999999,
    2,
    TRUE,
    TRUE,
    TRUE,
    FALSE,
    FALSE,
    TRUE,
    TRUE,
    FALSE,
    FALSE,
    TRUE,
    FALSE,
    2,
    0,
    TRUE,
    NOW(),
    NOW()
);


-- ------------------------------------------------------------
-- 7. Small Team
--
-- Three verified professionals.
--
-- Monthly: £25
-- Annual:  £250
-- ------------------------------------------------------------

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
VALUES
(
    'Small Team Monthly',
    'cleaner',
    'small_team',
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
    FALSE,
    TRUE,
    FALSE,
    3,
    0,
    TRUE,
    NOW(),
    NOW()
),
(
    'Small Team Annual',
    'cleaner',
    'small_team',
    25000,
    'annual',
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
    FALSE,
    TRUE,
    FALSE,
    3,
    0,
    TRUE,
    NOW(),
    NOW()
);


-- ------------------------------------------------------------
-- 8. Cleaning Company Annual
--
-- Monthly version is existing ID 3.
--
-- Monthly: £25
-- Annual:  £250
--
-- Includes 3 permanent team members.
-- Additional permanent member:
-- £2.99 monthly / £29.90 annual.
-- ------------------------------------------------------------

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
VALUES (
    'Cleaning Company Annual',
    'company',
    'company',
    25000,
    'annual',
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
    2990,
    TRUE,
    NOW(),
    NOW()
);


-- ------------------------------------------------------------
-- 9. Recruiter / Agency
--
-- Monthly: £25
-- Annual:  £250
--
-- Dedicated recruitment workflow.
-- ------------------------------------------------------------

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
VALUES
(
    'Recruiter / Agency Monthly',
    'recruiter',
    'recruiter',
    2500,
    'monthly',
    0,
    999999,
    1,
    TRUE,
    TRUE,
    FALSE,
    TRUE,
    FALSE,
    TRUE,
    FALSE,
    FALSE,
    FALSE,
    FALSE,
    TRUE,
    1,
    299,
    TRUE,
    NOW(),
    NOW()
),
(
    'Recruiter / Agency Annual',
    'recruiter',
    'recruiter',
    25000,
    'annual',
    0,
    999999,
    1,
    TRUE,
    TRUE,
    FALSE,
    TRUE,
    FALSE,
    TRUE,
    FALSE,
    FALSE,
    FALSE,
    FALSE,
    TRUE,
    1,
    2990,
    TRUE,
    NOW(),
    NOW()
);


-- ------------------------------------------------------------
-- 10. Validation constraints
-- ------------------------------------------------------------

ALTER TABLE subscription_plans
    ADD CONSTRAINT subscription_plans_plan_type_check
    CHECK (
        plan_type = ''
        OR plan_type IN (
            'household',
            'solo',
            'duo',
            'small_team',
            'company',
            'recruiter'
        )
    );


ALTER TABLE subscription_plans
    ADD CONSTRAINT subscription_plans_entitlement_values_check
    CHECK (
        included_permanent_seats >= 0
        AND extra_permanent_seat_price_pence >= 0
    );


COMMIT;