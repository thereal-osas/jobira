CREATE TABLE commercial_referral_payment_authorizations (
    request_id TEXT PRIMARY KEY,

    reward_id BIGINT NOT NULL UNIQUE
        REFERENCES commercial_referral_discount_rewards(id),

    user_id BIGINT NOT NULL REFERENCES users(id),

    plan_id BIGINT NOT NULL
        REFERENCES subscription_plans(id),

    authorization_kind TEXT NOT NULL
        CHECK (authorization_kind IN ('checkout', 'renewal')),

    stripe_customer_id TEXT NOT NULL
        CHECK (stripe_customer_id ~ '^cus_[A-Za-z0-9_]+$'),

    stripe_price_id TEXT NOT NULL
        CHECK (stripe_price_id ~ '^price_[A-Za-z0-9_]+$'),

    stripe_product_id TEXT NOT NULL
        CHECK (stripe_product_id ~ '^prod_[A-Za-z0-9_]+$'),

    stripe_coupon_id TEXT UNIQUE,

    stripe_session_id TEXT UNIQUE,

    stripe_subscription_id TEXT,

    stripe_invoice_id TEXT UNIQUE,

    currency TEXT NOT NULL DEFAULT 'gbp'
        CHECK (currency = 'gbp'),

    billing_interval TEXT NOT NULL DEFAULT 'monthly'
        CHECK (billing_interval = 'monthly'),

    base_amount_pence BIGINT NOT NULL
        CHECK (base_amount_pence BETWEEN 1 AND 2147483647),

    discount_amount_pence BIGINT NOT NULL
        CHECK (discount_amount_pence > 0),

    payable_amount_pence BIGINT NOT NULL
        CHECK (payable_amount_pence > 0),

    authorized_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),

    authorization_expires_at TIMESTAMPTZ NOT NULL,

    status TEXT NOT NULL DEFAULT 'reserved'
        CHECK (
            status IN (
                'reserved',
                'coupon_created',
                'submitted',
                'paid',
                'expired',
                'failed'
            )
        ),

    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),

    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),

    CONSTRAINT commercial_referral_auth_request_format
        CHECK (request_id ~ '^[A-Za-z0-9_-]{1,200}$'),

    CONSTRAINT commercial_referral_auth_exact_discount
        CHECK (
            discount_amount_pence =
                (base_amount_pence * 20 + 50) / 100
            AND payable_amount_pence =
                base_amount_pence - discount_amount_pence
        ),

    CONSTRAINT commercial_referral_auth_expiry
        CHECK (
            authorization_expires_at > authorized_at
            AND authorization_expires_at <=
                authorized_at + INTERVAL '24 hours'
        ),

    CONSTRAINT commercial_referral_auth_stripe_identifiers
        CHECK (
            (stripe_coupon_id IS NULL OR
                stripe_coupon_id ~ '^[A-Za-z0-9_-]{1,255}$')
            AND
            (stripe_session_id IS NULL OR
                stripe_session_id ~ '^cs_[A-Za-z0-9_]+$')
            AND
            (stripe_subscription_id IS NULL OR
                stripe_subscription_id ~ '^sub_[A-Za-z0-9_]+$')
            AND
            (stripe_invoice_id IS NULL OR
                stripe_invoice_id ~ '^in_[A-Za-z0-9_]+$')
        ),

    CONSTRAINT commercial_referral_auth_renewal_binding
        CHECK (
            authorization_kind <> 'renewal'
            OR (
                stripe_subscription_id IS NOT NULL
                AND stripe_invoice_id IS NOT NULL
                AND stripe_session_id IS NULL
            )
        ),

    CONSTRAINT commercial_referral_auth_coupon_binding
        CHECK (
            status NOT IN ('coupon_created', 'submitted', 'paid')
            OR stripe_coupon_id IS NOT NULL
        ),

    CONSTRAINT commercial_referral_auth_checkout_binding
        CHECK (
            authorization_kind <> 'checkout'
            OR status NOT IN ('submitted', 'paid')
            OR stripe_session_id IS NOT NULL
        ),

    CONSTRAINT commercial_referral_auth_paid_binding
        CHECK (
            status <> 'paid'
            OR (
                stripe_invoice_id IS NOT NULL
                AND stripe_subscription_id IS NOT NULL
            )
        )
);

CREATE UNIQUE INDEX commercial_referral_auth_pending_user
ON commercial_referral_payment_authorizations(user_id)
WHERE status IN ('reserved', 'coupon_created', 'submitted');

CREATE INDEX commercial_referral_auth_customer_lookup
ON commercial_referral_payment_authorizations(
    stripe_customer_id,
    stripe_subscription_id,
    status
);

CREATE OR REPLACE FUNCTION protect_commercial_referral_payment_auth()
RETURNS TRIGGER
LANGUAGE plpgsql
AS $$
DECLARE
    reward commercial_referral_discount_rewards%ROWTYPE;
BEGIN
    IF TG_OP = 'DELETE' THEN
        RAISE EXCEPTION
            'Referral payment authorization cannot be deleted';
    END IF;

    IF TG_OP = 'INSERT' THEN
        IF NEW.status <> 'reserved' THEN
            RAISE EXCEPTION
                'Authorization must begin reserved';
        END IF;

        IF NEW.stripe_coupon_id IS NOT NULL
           OR NEW.stripe_session_id IS NOT NULL THEN
            RAISE EXCEPTION
                'Authorization contains premature Stripe binding';
        END IF;

        IF NEW.authorization_kind = 'checkout'
           AND (
               NEW.stripe_invoice_id IS NOT NULL
               OR NEW.stripe_subscription_id IS NOT NULL
           ) THEN
            RAISE EXCEPTION
                'Checkout authorization contains premature payment binding';
        END IF;

        SELECT *
        INTO reward
        FROM commercial_referral_discount_rewards
        WHERE id = NEW.reward_id
        FOR UPDATE;

        IF NOT FOUND
           OR reward.status <> 'reserved'
           OR reward.beneficiary_user_id <> NEW.user_id
           OR reward.reservation_key IS DISTINCT FROM NEW.request_id
           OR reward.discount_percentage <> 20
           OR reward.reserved_at IS NULL
           OR NEW.authorized_at < reward.reserved_at THEN
            RAISE EXCEPTION
                'Authorization does not match reserved referral reward';
        END IF;

        IF NOT EXISTS (
            SELECT 1
            FROM users u
            JOIN billing_customers bc
              ON bc.user_id = u.id
            JOIN subscription_plans sp
              ON sp.id = NEW.plan_id
            WHERE u.id = NEW.user_id
              AND u.account_status = 'active'
              AND u.account_family IN (
                  'solo', 'duo', 'small_team', 'company'
              )
              AND bc.stripe_customer_id =
                  NEW.stripe_customer_id
              AND sp.plan_type = u.account_family
              AND sp.role_type = u.role
              AND sp.is_active = TRUE
              AND sp.billing_interval = 'monthly'
              AND sp.subscription_tier IN (
                  'standard', 'premium'
              )
              AND sp.stripe_price_id = NEW.stripe_price_id
              AND sp.price_pence = NEW.base_amount_pence
        ) THEN
            RAISE EXCEPTION
                'Authorization does not match eligible catalogue ownership';
        END IF;

        IF NEW.authorization_kind = 'renewal'
           AND NOT EXISTS (
               SELECT 1
               FROM user_subscriptions us
               WHERE us.user_id = NEW.user_id
                 AND us.plan_id = NEW.plan_id
                 AND us.stripe_subscription_id =
                     NEW.stripe_subscription_id
                 AND us.status IN ('active', 'past_due')
                 AND (
                     us.cancel_at IS NULL
                     OR us.cancel_at > NEW.authorized_at
                 )
           ) THEN
            RAISE EXCEPTION
                'Renewal authorization has no eligible subscription';
        END IF;

        RETURN NEW;
    END IF;

    IF OLD.status IN ('paid', 'expired', 'failed') THEN
        RAISE EXCEPTION
            'Terminal referral authorization is immutable';
    END IF;

    IF ROW(
        NEW.request_id,
        NEW.reward_id,
        NEW.user_id,
        NEW.plan_id,
        NEW.authorization_kind,
        NEW.stripe_customer_id,
        NEW.stripe_price_id,
        NEW.stripe_product_id,
        NEW.currency,
        NEW.billing_interval,
        NEW.base_amount_pence,
        NEW.discount_amount_pence,
        NEW.payable_amount_pence,
        NEW.authorized_at,
        NEW.authorization_expires_at,
        NEW.created_at
    ) IS DISTINCT FROM ROW(
        OLD.request_id,
        OLD.reward_id,
        OLD.user_id,
        OLD.plan_id,
        OLD.authorization_kind,
        OLD.stripe_customer_id,
        OLD.stripe_price_id,
        OLD.stripe_product_id,
        OLD.currency,
        OLD.billing_interval,
        OLD.base_amount_pence,
        OLD.discount_amount_pence,
        OLD.payable_amount_pence,
        OLD.authorized_at,
        OLD.authorization_expires_at,
        OLD.created_at
    ) THEN
        RAISE EXCEPTION
            'Referral authorization identity or amount is immutable';
    END IF;

    IF (
        OLD.stripe_coupon_id IS NOT NULL
        AND NEW.stripe_coupon_id IS DISTINCT FROM OLD.stripe_coupon_id
    ) OR (
        OLD.stripe_session_id IS NOT NULL
        AND NEW.stripe_session_id IS DISTINCT FROM OLD.stripe_session_id
    ) OR (
        OLD.stripe_subscription_id IS NOT NULL
        AND NEW.stripe_subscription_id IS DISTINCT FROM OLD.stripe_subscription_id
    ) OR (
        OLD.stripe_invoice_id IS NOT NULL
        AND NEW.stripe_invoice_id IS DISTINCT FROM OLD.stripe_invoice_id
    ) THEN
        RAISE EXCEPTION
            'Existing Stripe binding cannot be replaced';
    END IF;

    IF NOT (
        (OLD.status = 'reserved'
            AND NEW.status IN (
                'coupon_created', 'expired', 'failed'
            ))
        OR
        (OLD.status = 'coupon_created'
            AND NEW.status IN (
                'submitted', 'expired', 'failed'
            ))
        OR
        (OLD.status = 'submitted'
            AND NEW.status IN (
                'paid', 'expired', 'failed'
            ))
    ) THEN
        RAISE EXCEPTION
            'Invalid referral authorization state transition';
    END IF;

    IF NEW.status IN ('coupon_created', 'submitted')
       AND NOW() >= NEW.authorization_expires_at THEN
        RAISE EXCEPTION
            'Referral payment authorization expired';
    END IF;

    IF NEW.status = 'paid' THEN
        IF NOT EXISTS (
            SELECT 1
            FROM commercial_referral_discount_rewards r
            JOIN commercial_subscription_payments p
              ON p.stripe_invoice_id = r.stripe_invoice_id
             AND p.user_id = r.beneficiary_user_id
            WHERE r.id = NEW.reward_id
              AND r.beneficiary_user_id = NEW.user_id
              AND r.reservation_key = NEW.request_id
              AND r.status = 'consumed'
              AND p.stripe_invoice_id = NEW.stripe_invoice_id
              AND p.stripe_customer_id = NEW.stripe_customer_id
              AND p.stripe_subscription_id = NEW.stripe_subscription_id
              AND p.stripe_price_id = NEW.stripe_price_id
              AND p.plan_id = NEW.plan_id
              AND p.billing_interval = 'monthly'
              AND p.currency = 'gbp'
              AND p.amount_paid_pence = NEW.payable_amount_pence
              AND p.paid_at >=
                  date_trunc('second', NEW.authorized_at)
              AND p.paid_at < NEW.authorization_expires_at
              AND p.fully_refunded = FALSE
              AND p.dispute_lost = FALSE
        ) THEN
            RAISE EXCEPTION
                'Paid authorization requires matching consumed reward and payment';
        END IF;
    END IF;

    NEW.updated_at := NOW();

    RETURN NEW;
END;
$$;

CREATE TRIGGER commercial_referral_payment_auth_guard
BEFORE INSERT OR UPDATE OR DELETE
ON commercial_referral_payment_authorizations
FOR EACH ROW
EXECUTE FUNCTION protect_commercial_referral_payment_auth();