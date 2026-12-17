BEGIN;

-- Sell the standard and premium plans and retire the older price list.
-- The retirement trigger (000044) queues each retired plan as usual.
UPDATE subscription_plans
SET is_active = FALSE, updated_at = NOW()
WHERE subscription_tier = 'legacy'
  AND is_active = TRUE;

UPDATE subscription_plans
SET is_active = TRUE, updated_at = NOW()
WHERE subscription_tier IN ('standard', 'premium')
  AND is_active = FALSE;

COMMIT;
