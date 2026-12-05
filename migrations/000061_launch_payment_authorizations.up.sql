CREATE TABLE launch_payment_authorizations (
    request_id TEXT PRIMARY KEY,

    user_id BIGINT NOT NULL REFERENCES users(id),
    plan_id BIGINT NOT NULL REFERENCES subscription_plans(id),

    payment_kind TEXT NOT NULL
        CHECK (payment_kind IN ('checkout', 'renewal')),

    stripe_customer_id TEXT NOT NULL,
    stripe_price_id TEXT NOT NULL,
    stripe_product_id TEXT NOT NULL,

    stripe_coupon_id TEXT UNIQUE,
    stripe_session_id TEXT UNIQUE,
    stripe_invoice_id TEXT UNIQUE,
    stripe_subscription_id TEXT,

    billing_interval TEXT NOT NULL DEFAULT 'monthly'
        CHECK (billing_interval = 'monthly'),

    currency TEXT NOT NULL DEFAULT 'gbp'
        CHECK (currency = 'gbp'),

    base_amount_pence BIGINT NOT NULL
        CHECK (base_amount_pence BETWEEN 1 AND 2147483647),

    discount_percentage INTEGER NOT NULL DEFAULT 20
        CHECK (discount_percentage = 20),

    discount_amount_pence BIGINT NOT NULL,

    payable_amount_pence BIGINT NOT NULL,

    authorized_at TIMESTAMPTZ NOT NULL,
    discount_starts_at TIMESTAMPTZ NOT NULL,
    discount_ends_at TIMESTAMPTZ NOT NULL,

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

    CHECK (request_id ~ '^[A-Za-z0-9_-]{1,200}$'),

    CHECK (stripe_customer_id ~ '^cus_[A-Za-z0-9]+$'),
    CHECK (stripe_price_id ~ '^price_[A-Za-z0-9]+$'),
    CHECK (stripe_product_id ~ '^prod_[A-Za-z0-9]+$'),

    CHECK (
        stripe_subscription_id IS NULL
        OR stripe_subscription_id ~ '^sub_[A-Za-z0-9]+$'
    ),

    CHECK (
        stripe_session_id IS NULL
        OR stripe_session_id ~ '^cs_[A-Za-z0-9_]+$'
    ),

    CHECK (
        stripe_invoice_id IS NULL
        OR stripe_invoice_id ~ '^in_[A-Za-z0-9]+$'
    ),

    CHECK (
        stripe_coupon_id IS NULL
        OR length(btrim(stripe_coupon_id)) > 0
    ),

    CHECK (
        discount_amount_pence =
            (base_amount_pence * 20 + 50) / 100
        AND discount_amount_pence > 0
    ),

    CHECK (
        payable_amount_pence =
            base_amount_pence - discount_amount_pence
        AND payable_amount_pence > 0
    ),

    CHECK (
        discount_starts_at <= authorized_at
        AND authorized_at < discount_ends_at
    ),

    CHECK (
        payment_kind <> 'renewal'
        OR (
            stripe_subscription_id IS NOT NULL
            AND stripe_invoice_id IS NOT NULL
            AND stripe_session_id IS NULL
        )
    ),

    CHECK (
        status NOT IN ('coupon_created', 'submitted', 'paid')
        OR stripe_coupon_id IS NOT NULL
    ),

    CHECK (
        status NOT IN ('submitted', 'paid')
        OR payment_kind <> 'checkout'
        OR stripe_session_id IS NOT NULL
    ),

    CHECK (
        status <> 'paid'
        OR (
            stripe_invoice_id IS NOT NULL
            AND stripe_subscription_id IS NOT NULL
        )
    )
);

CREATE UNIQUE INDEX launch_payment_pending_checkout_user
ON launch_payment_authorizations (user_id)
WHERE payment_kind = 'checkout'
AND status IN ('reserved', 'coupon_created', 'submitted');

CREATE INDEX launch_payment_subscription_lookup
ON launch_payment_authorizations (stripe_subscription_id);

CREATE INDEX launch_payment_recovery_lookup
ON launch_payment_authorizations (status, updated_at);

CREATE FUNCTION protect_launch_payment_authorization()
RETURNS TRIGGER
LANGUAGE plpgsql
AS $$
BEGIN
    IF ROW(
        NEW.request_id,
        NEW.user_id,
        NEW.plan_id,
        NEW.payment_kind,
        NEW.stripe_customer_id,
        NEW.stripe_price_id,
        NEW.stripe_product_id,
        NEW.billing_interval,
        NEW.currency,
        NEW.base_amount_pence,
        NEW.discount_percentage,
        NEW.discount_amount_pence,
        NEW.payable_amount_pence,
        NEW.authorized_at,
        NEW.discount_starts_at,
        NEW.discount_ends_at,
        NEW.created_at
    ) IS DISTINCT FROM ROW(
        OLD.request_id,
        OLD.user_id,
        OLD.plan_id,
        OLD.payment_kind,
        OLD.stripe_customer_id,
        OLD.stripe_price_id,
        OLD.stripe_product_id,
        OLD.billing_interval,
        OLD.currency,
        OLD.base_amount_pence,
        OLD.discount_percentage,
        OLD.discount_amount_pence,
        OLD.payable_amount_pence,
        OLD.authorized_at,
        OLD.discount_starts_at,
        OLD.discount_ends_at,
        OLD.created_at
    ) THEN
        RAISE EXCEPTION 'Launch payment evidence is immutable'
            USING ERRCODE = '23514';
    END IF;

    IF (
        OLD.stripe_coupon_id IS NOT NULL
        AND NEW.stripe_coupon_id
            IS DISTINCT FROM OLD.stripe_coupon_id
    ) OR (
        OLD.stripe_session_id IS NOT NULL
        AND NEW.stripe_session_id
            IS DISTINCT FROM OLD.stripe_session_id
    ) OR (
        OLD.stripe_invoice_id IS NOT NULL
        AND NEW.stripe_invoice_id
            IS DISTINCT FROM OLD.stripe_invoice_id
    ) OR (
        OLD.stripe_subscription_id IS NOT NULL
        AND NEW.stripe_subscription_id
            IS DISTINCT FROM OLD.stripe_subscription_id
    ) THEN
        RAISE EXCEPTION 'Stripe payment binding is immutable'
            USING ERRCODE = '23514';
    END IF;

    IF OLD.status <> NEW.status AND NOT (
        (
            OLD.status = 'reserved'
            AND NEW.status IN (
                'coupon_created', 'expired', 'failed'
            )
        )
        OR (
            OLD.status = 'coupon_created'
            AND NEW.status IN (
                'submitted', 'expired', 'failed'
            )
        )
        OR (
            OLD.status = 'submitted'
            AND NEW.status IN (
                'paid', 'expired', 'failed'
            )
        )
    ) THEN
        RAISE EXCEPTION 'Invalid launch payment transition'
            USING ERRCODE = '23514';
    END IF;

    IF OLD.status IN ('paid', 'expired', 'failed')
        AND NEW IS DISTINCT FROM OLD
    THEN
        RAISE EXCEPTION 'Terminal launch payment is immutable'
            USING ERRCODE = '23514';
    END IF;

    RETURN NEW;
END;
$$;

CREATE TRIGGER protect_launch_payment_authorization_trigger
BEFORE UPDATE ON launch_payment_authorizations
FOR EACH ROW
EXECUTE FUNCTION protect_launch_payment_authorization();
