BEGIN;

-- Remove plans created by migration 000011.
--
-- ID 3 existed before this migration, so it must NOT be deleted.

DELETE FROM subscription_plans
WHERE
    id <> 3
    AND plan_type IN (
        'household',
        'solo',
        'duo',
        'small_team',
        'company',
        'recruiter'
    );


-- Restore original Company Starter plan.

UPDATE subscription_plans
SET
    name = 'Company Starter',
    role_type = 'company',
    price_pence = 2000,
    billing_interval = 'monthly',
    application_limit = 999999,
    job_post_limit = 20,
    cleaner_seat_limit = 3,
    is_active = TRUE,
    updated_at = NOW()
WHERE id = 3;


-- Restore the previously active legacy plans.

UPDATE subscription_plans
SET
    is_active = TRUE,
    updated_at = NOW()
WHERE id IN (1, 2, 4);

-- Company Pro Plus was already inactive before this migration.
UPDATE subscription_plans
SET
    is_active = FALSE,
    updated_at = NOW()
WHERE id = 6;


ALTER TABLE subscription_plans
    DROP CONSTRAINT IF EXISTS subscription_plans_entitlement_values_check;

ALTER TABLE subscription_plans
    DROP CONSTRAINT IF EXISTS subscription_plans_plan_type_check;


ALTER TABLE subscription_plans
    DROP COLUMN IF EXISTS extra_permanent_seat_price_pence,
    DROP COLUMN IF EXISTS included_permanent_seats,
    DROP COLUMN IF EXISTS applicant_management,
    DROP COLUMN IF EXISTS shared_team_profile,
    DROP COLUMN IF EXISTS company_profile,
    DROP COLUMN IF EXISTS my_cleaners_enabled,
    DROP COLUMN IF EXISTS rebooking_enabled,
    DROP COLUMN IF EXISTS job_pulse_enabled,
    DROP COLUMN IF EXISTS domestic_only,
    DROP COLUMN IF EXISTS recruitment_tools,
    DROP COLUMN IF EXISTS team_management,
    DROP COLUMN IF EXISTS analytics_enabled,
    DROP COLUMN IF EXISTS posting_included,
    DROP COLUMN IF EXISTS plan_type;


COMMIT;
