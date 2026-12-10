package subscriptionaccess

// effectiveSubscriptionStatusSQL prevents stale active
// subscriptions from granting paid entitlements.
//
// Subscription billing timestamps are stored in UTC.
// Use the database clock so expiry does not depend on
// the application server's local timezone.
const effectiveSubscriptionStatusSQL = `
    CASE
        WHEN us.status = 'active'
            AND (
                us.current_period_end IS NULL
                OR us.current_period_end <=
                    (NOW() AT TIME ZONE 'UTC')
                OR (
                    us.cancel_at IS NOT NULL
                    AND us.cancel_at <=
                        (NOW() AT TIME ZONE 'UTC')
                )
            )
        THEN 'expired'
        ELSE COALESCE(us.status, 'none')
    END
`
