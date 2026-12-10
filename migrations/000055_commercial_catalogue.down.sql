BEGIN;

DO $$
BEGIN
    IF EXISTS (
        SELECT 1
        FROM user_subscriptions us
        JOIN subscription_plans sp ON sp.id = us.plan_id
        WHERE sp.subscription_tier IN ('standard', 'premium')
    ) OR EXISTS (
        SELECT 1
        FROM billing_checkout_sessions b
        JOIN subscription_plans sp ON sp.id = b.plan_id
        WHERE sp.subscription_tier IN ('standard', 'premium')
    ) OR EXISTS (
        SELECT 1
        FROM subscription_plans
        WHERE subscription_tier IN ('standard', 'premium')
          AND (
              is_active
              OR COALESCE(stripe_price_id, '') <> ''
          )
    ) THEN
        RAISE EXCEPTION
            'Cannot remove commercial plans with billing history or active mappings';
    END IF;
END $$;

DELETE FROM subscription_plans
WHERE subscription_tier IN ('standard', 'premium');

DROP INDEX subscription_plans_commercial_catalogue_idx;

ALTER TABLE subscription_plans
DROP CONSTRAINT subscription_plans_commercial_price_check;

ALTER TABLE subscription_plans
DROP CONSTRAINT subscription_plans_tier_check;

ALTER TABLE subscription_plans
DROP COLUMN subscription_tier;

COMMIT;