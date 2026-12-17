BEGIN;

UPDATE subscription_plans
SET is_active = FALSE, updated_at = NOW()
WHERE subscription_tier IN ('standard', 'premium')
  AND is_active = TRUE;

-- An unfinished retirement blocks reactivation. Clear the ones 000086 queued,
-- and those just queued above, so migrating up again works.
DELETE FROM subscription_plan_retirements
WHERE status <> 'completed';

UPDATE subscription_plans
SET is_active = TRUE, updated_at = NOW()
WHERE subscription_tier = 'legacy'
  AND is_active = FALSE;

COMMIT;
