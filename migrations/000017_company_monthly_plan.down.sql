-- Intentionally a no-op. On existing databases the monthly company plan is
-- the converted ID 3 row, which user subscriptions reference, so it must not
-- be deleted here. Rolling back 000011 removes it on fresh databases.
SELECT 1;
