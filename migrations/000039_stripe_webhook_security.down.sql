BEGIN;

DROP INDEX IF EXISTS uq_user_subscriptions_stripe_subscription;
DROP INDEX IF EXISTS uq_billing_checkout_stripe_subscription;
DROP TABLE IF EXISTS stripe_webhook_events;

COMMIT;