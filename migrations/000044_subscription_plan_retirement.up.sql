CREATE TABLE subscription_plan_retirements (
    id BIGSERIAL PRIMARY KEY,
    plan_id BIGINT NOT NULL REFERENCES subscription_plans(id),
    status TEXT NOT NULL DEFAULT 'pending',
    attempts INTEGER NOT NULL DEFAULT 0,
    next_attempt_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    locked_until TIMESTAMPTZ,
    last_error TEXT,
    completed_at TIMESTAMPTZ,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),

    CONSTRAINT subscription_plan_retirement_status_check
        CHECK (status IN (
            'pending',
            'processing',
            'retry',
            'completed'
        )),

    CONSTRAINT subscription_plan_retirement_attempts_check
        CHECK (attempts >= 0),

    CONSTRAINT subscription_plan_retirement_lease_check
        CHECK (
            (status = 'processing' AND locked_until IS NOT NULL)
            OR
            (status <> 'processing' AND locked_until IS NULL)
        ),

    CONSTRAINT subscription_plan_retirement_completion_check
        CHECK (
            (status = 'completed' AND completed_at IS NOT NULL)
            OR
            (status <> 'completed' AND completed_at IS NULL)
        )
);

CREATE UNIQUE INDEX subscription_plan_retirement_open_idx
    ON subscription_plan_retirements(plan_id)
    WHERE status <> 'completed';

CREATE INDEX subscription_plan_retirement_retry_idx
    ON subscription_plan_retirements(next_attempt_at, id)
    WHERE status IN ('pending', 'retry');

CREATE INDEX subscription_plan_retirement_lease_idx
    ON subscription_plan_retirements(locked_until, id)
    WHERE status = 'processing';

CREATE FUNCTION queue_subscription_plan_retirement()
RETURNS TRIGGER
LANGUAGE plpgsql
AS $$
BEGIN
    IF OLD.is_active = TRUE
       AND NEW.is_active = FALSE THEN

        INSERT INTO subscription_plan_retirements (
            plan_id
        )
        VALUES (NEW.id)
        ON CONFLICT (plan_id)
        WHERE status <> 'completed'
        DO NOTHING;

    ELSIF OLD.is_active = FALSE
          AND NEW.is_active = TRUE THEN

        IF EXISTS (
            SELECT 1
            FROM subscription_plan_retirements
            WHERE plan_id = NEW.id
              AND status <> 'completed'
        ) THEN
            RAISE EXCEPTION
                'Subscription plan retirement is unfinished'
                USING ERRCODE = '23514';
        END IF;

    END IF;

    RETURN NEW;
END;
$$;

CREATE TRIGGER subscription_plan_retirement_trigger
AFTER UPDATE OF is_active
ON subscription_plans
FOR EACH ROW
WHEN (OLD.is_active IS DISTINCT FROM NEW.is_active)
EXECUTE FUNCTION queue_subscription_plan_retirement();


CREATE FUNCTION queue_late_retirement_checkout()
RETURNS TRIGGER
LANGUAGE plpgsql
AS $$
DECLARE
    plan_active BOOLEAN;
BEGIN
    IF NEW.status <> 'created' THEN
        RETURN NEW;
    END IF;

    SELECT is_active
    INTO plan_active
    FROM subscription_plans
    WHERE id = NEW.plan_id
    FOR UPDATE;

    IF NOT FOUND THEN
        RAISE EXCEPTION 'Checkout plan does not exist'
            USING ERRCODE = '23503';
    END IF;

    IF plan_active = FALSE THEN
        INSERT INTO subscription_plan_retirements (
            plan_id
        )
        VALUES (NEW.plan_id)
        ON CONFLICT (plan_id)
        WHERE status <> 'completed'
        DO NOTHING;

        UPDATE subscription_plan_retirements
        SET status = 'retry',
            locked_until = NULL,
            next_attempt_at = NOW(),
            updated_at = NOW()
        WHERE plan_id = NEW.plan_id
          AND status = 'processing';
    END IF;

    RETURN NEW;
END;
$$;

CREATE TRIGGER late_retirement_checkout_trigger
AFTER INSERT ON billing_checkout_sessions
FOR EACH ROW
EXECUTE FUNCTION queue_late_retirement_checkout();


ALTER TABLE billing_checkout_sessions
ADD COLUMN purchase_stripe_price_id TEXT;

ALTER TABLE billing_checkout_sessions
ADD CONSTRAINT billing_checkout_purchase_price_valid
CHECK (
    purchase_stripe_price_id IS NULL
    OR (
        purchase_stripe_price_id ~ '^price_[A-Za-z0-9_]+$'
        AND length(purchase_stripe_price_id) <= 255
    )
);

CREATE FUNCTION protect_checkout_purchase_price()
RETURNS TRIGGER LANGUAGE plpgsql AS $$
BEGIN
    IF OLD.purchase_stripe_price_id
       IS DISTINCT FROM NEW.purchase_stripe_price_id THEN
        RAISE EXCEPTION 'Checkout purchase price is immutable'
            USING ERRCODE = '23514';
    END IF;

    IF OLD.purchase_stripe_price_id IS NOT NULL AND (
        OLD.user_id IS DISTINCT FROM NEW.user_id
        OR OLD.plan_id IS DISTINCT FROM NEW.plan_id
        OR OLD.stripe_session_id IS DISTINCT FROM NEW.stripe_session_id
        OR OLD.stripe_customer_id IS DISTINCT FROM NEW.stripe_customer_id
    ) THEN
        RAISE EXCEPTION 'Checkout purchase identity is immutable'
            USING ERRCODE = '23514';
    END IF;

    RETURN NEW;
END;
$$;

CREATE TRIGGER checkout_purchase_price_protection
BEFORE UPDATE ON billing_checkout_sessions
FOR EACH ROW
EXECUTE FUNCTION protect_checkout_purchase_price();
