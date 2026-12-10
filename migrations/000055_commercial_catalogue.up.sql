BEGIN;

ALTER TABLE subscription_plans
ADD COLUMN subscription_tier varchar(16)
NOT NULL DEFAULT 'legacy';

ALTER TABLE subscription_plans
ADD CONSTRAINT subscription_plans_tier_check
CHECK (
    subscription_tier IN ('legacy', 'standard', 'premium')
);

ALTER TABLE subscription_plans
ADD CONSTRAINT subscription_plans_commercial_price_check
CHECK (
    subscription_tier = 'legacy'
    OR (
        price_pence > 0
        AND billing_interval IN ('monthly', 'annual')
    )
);

CREATE UNIQUE INDEX subscription_plans_commercial_catalogue_idx
ON subscription_plans (
    plan_type,
    subscription_tier,
    billing_interval
)
WHERE subscription_tier IN ('standard', 'premium');

WITH families (
    plan_type,
    role_type,
    display_name,
    standard_price,
    premium_price
) AS (
    VALUES
        ('solo', 'cleaner', 'Solo Cleaner', 899, 1199),
        ('duo', 'cleaner', 'Duo', 1199, 1499),
        ('small_team', 'cleaner', 'Small Cleaning Team', 2000, 2500),
        ('company', 'company', 'Cleaning Company', 2499, 2999),
        ('recruiter', 'recruiter', 'Recruiter Agency', 2499, 2999),
        ('household', 'client', 'Household', 499, 799),
        ('business_client', 'client', 'Property Business Client', 1499, 1999)
),
tiers AS (
    SELECT
        f.*,
        t.tier,
        CASE
            WHEN t.tier = 'standard'
            THEN standard_price
            ELSE premium_price
        END AS monthly_price
    FROM families f
    CROSS JOIN (
        VALUES ('standard'), ('premium')
    ) AS t(tier)
),
catalogue AS (
    SELECT
        t.*,
        b.interval_name,
        b.multiplier
    FROM tiers t
    CROSS JOIN (
        VALUES ('monthly', 1), ('annual', 10)
    ) AS b(interval_name, multiplier)
)
INSERT INTO subscription_plans (
    name,
    role_type,
    plan_type,
    subscription_tier,
    price_pence,
    billing_interval,
    application_limit,
    job_post_limit,
    cleaner_seat_limit,
    posting_included,
    analytics_enabled,
    domestic_only,
    job_pulse_enabled,
    included_permanent_seats,
    extra_permanent_seat_price_pence,
    stripe_price_id,
    is_active
)
SELECT
    display_name || ' ' ||
        INITCAP(tier) || ' ' ||
        INITCAP(interval_name),
    role_type,
    plan_type,
    tier,
    monthly_price * multiplier,
    interval_name,
    CASE
        WHEN role_type IN ('cleaner', 'company')
        THEN 2147483647
        ELSE 0
    END,
    CASE
        WHEN role_type IN ('client', 'company', 'recruiter')
        THEN 2147483647
        ELSE 0
    END,
    CASE
        WHEN plan_type = 'company' THEN 4
        WHEN plan_type = 'duo' THEN 2
        ELSE 1
    END,
    role_type IN ('client', 'company', 'recruiter'),
    plan_type = 'solo',
    plan_type = 'household',
    plan_type = 'solo',
    CASE
        WHEN plan_type = 'company' THEN 4
        ELSE 0
    END,
    CASE
        WHEN plan_type = 'company'
        THEN 299 * multiplier
        ELSE 0
    END,
    NULL,
    false
FROM catalogue;

COMMIT;