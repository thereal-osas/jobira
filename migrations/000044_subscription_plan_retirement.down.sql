DROP TRIGGER IF EXISTS checkout_purchase_price_protection
ON billing_checkout_sessions;

DROP FUNCTION IF EXISTS protect_checkout_purchase_price();

ALTER TABLE billing_checkout_sessions
DROP CONSTRAINT IF EXISTS billing_checkout_purchase_price_valid;

ALTER TABLE billing_checkout_sessions
DROP COLUMN IF EXISTS purchase_stripe_price_id;

DROP TRIGGER late_retirement_checkout_trigger
    ON billing_checkout_sessions;

DROP FUNCTION queue_late_retirement_checkout();

DROP TRIGGER subscription_plan_retirement_trigger
    ON subscription_plans;

DROP FUNCTION queue_subscription_plan_retirement();

DROP TABLE subscription_plan_retirements;