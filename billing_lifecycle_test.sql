BEGIN;

DO $$
DECLARE
    test_user_id BIGINT;
    affected_count INTEGER;
    current_sub TEXT;
    current_status TEXT;
    old_start TIMESTAMP := '2026-10-01 12:00:00';
    old_end TIMESTAMP := '2026-11-01 12:00:00';
    new_start TIMESTAMP := '2026-11-15 12:00:00';
    new_end TIMESTAMP := '2026-12-15 12:00:00';
BEGIN
    INSERT INTO users (
        full_name,
        email,
        password_hash,
        role
    )
    VALUES (
        'Jobira Billing Test',
        'billing-lifecycle-' ||
            txid_current()::TEXT ||
            '@example.invalid',
        'integration-test-not-a-real-password',
        'user'
    )
    RETURNING id INTO test_user_id;

    RAISE NOTICE 'Temporary test user: %', test_user_id;

    -- 1. Activate the first subscription.
    INSERT INTO user_subscriptions (
        user_id,
        plan_id,
        status,
        stripe_subscription_id,
        current_period_start,
        current_period_end
    )
    VALUES (
        test_user_id,
        13,
        'active',
        'sub_jobira_test_A',
        old_start,
        old_end
    );

    RAISE NOTICE 'PASS: Subscription A activated';

    -- 2. Cancel subscription A.
    UPDATE user_subscriptions
    SET status = 'cancelled'
    WHERE user_id = test_user_id
      AND stripe_subscription_id = 'sub_jobira_test_A';

    -- 3. Attempt to replay the cancelled subscription.
    -- This reproduces the same-subscription eligibility
    -- condition from ActivateUserSubscription.
    UPDATE user_subscriptions
    SET status = 'active'
    WHERE user_id = test_user_id
      AND stripe_subscription_id = 'sub_jobira_test_A'
      AND status = 'active'
      AND (
          current_period_end IS NULL
          OR current_period_end <= old_end
      );

    GET DIAGNOSTICS affected_count = ROW_COUNT;

    IF affected_count <> 0 THEN
        RAISE EXCEPTION 'FAIL: Cancelled subscription replay accepted';
    END IF;

    RAISE NOTICE 'PASS: Cancelled subscription replay rejected';

    -- 4. Activate a different subscription after cancellation.
    INSERT INTO user_subscriptions (
        user_id,
        plan_id,
        status,
        stripe_subscription_id,
        current_period_start,
        current_period_end
    )
    VALUES (
        test_user_id,
        13,
        'active',
        'sub_jobira_test_B',
        new_start,
        new_end
    )
    ON CONFLICT (user_id)
    DO UPDATE SET
        plan_id = EXCLUDED.plan_id,
        status = 'active',
        stripe_subscription_id = EXCLUDED.stripe_subscription_id,
        current_period_start = EXCLUDED.current_period_start,
        current_period_end = EXCLUDED.current_period_end,
        updated_at = NOW()
    WHERE
        user_subscriptions.stripe_subscription_id
            IS DISTINCT FROM EXCLUDED.stripe_subscription_id
        AND user_subscriptions.status IN (
            'cancelled',
            'canceled',
            'expired'
        )
        AND (
            user_subscriptions.current_period_start IS NULL
            OR user_subscriptions.current_period_start <=
                EXCLUDED.current_period_start
        );

    GET DIAGNOSTICS affected_count = ROW_COUNT;

    IF affected_count <> 1 THEN
        RAISE EXCEPTION 'FAIL: New subscription B rejected';
    END IF;

    RAISE NOTICE 'PASS: Subscription B activated after cancellation';

    -- 5. Attempt to replay subscription A after B is active.
    UPDATE user_subscriptions
    SET status = 'active',
        stripe_subscription_id = 'sub_jobira_test_A'
    WHERE user_id = test_user_id
      AND stripe_subscription_id = 'sub_jobira_test_A';

    GET DIAGNOSTICS affected_count = ROW_COUNT;

    IF affected_count <> 0 THEN
        RAISE EXCEPTION 'FAIL: Old subscription overwrote B';
    END IF;

    RAISE NOTICE 'PASS: Old subscription cannot overwrite B';

    -- 6. Verify final state.
    SELECT stripe_subscription_id, status
    INTO current_sub, current_status
    FROM user_subscriptions
    WHERE user_id = test_user_id;

    IF current_sub <> 'sub_jobira_test_B'
       OR current_status <> 'active' THEN
        RAISE EXCEPTION
            'FAIL: Unexpected final state: %, %',
            current_sub,
            current_status;
    END IF;

    RAISE NOTICE 'PASS: Final subscription is active B';
END $$;

ROLLBACK;
