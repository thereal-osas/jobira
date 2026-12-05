ALTER TABLE referral_redemptions
ADD CONSTRAINT referral_redemptions_referred_user_unique
UNIQUE (referred_user_id);

ALTER TABLE referral_redemptions
ADD CONSTRAINT referral_redemptions_no_self_referral
CHECK (referrer_id <> referred_user_id);

ALTER TABLE referral_redemptions
ADD CONSTRAINT referral_redemptions_identity_unique
UNIQUE (id, referrer_id, referred_user_id);

CREATE TABLE commercial_subscription_payments (
    stripe_invoice_id TEXT PRIMARY KEY
        CHECK (stripe_invoice_id ~ '^in_[A-Za-z0-9_]+$'),

    user_id BIGINT NOT NULL REFERENCES users(id),
    plan_id BIGINT NOT NULL REFERENCES subscription_plans(id),

    stripe_customer_id TEXT NOT NULL
        CHECK (stripe_customer_id ~ '^cus_[A-Za-z0-9_]+$'),

    stripe_subscription_id TEXT NOT NULL
        CHECK (stripe_subscription_id ~ '^sub_[A-Za-z0-9_]+$'),

    stripe_price_id TEXT NOT NULL
        CHECK (stripe_price_id ~ '^price_[A-Za-z0-9_]+$'),

    account_family TEXT NOT NULL
        CHECK (account_family IN (
            'solo', 'duo', 'small_team', 'company',
            'recruiter', 'household', 'business_client'
        )),

    billing_interval TEXT NOT NULL
        CHECK (billing_interval IN ('monthly', 'annual')),

    currency TEXT NOT NULL DEFAULT 'gbp'
        CHECK (currency = 'gbp'),

    amount_paid_pence BIGINT NOT NULL
        CHECK (amount_paid_pence > 0),

    paid_at TIMESTAMPTZ NOT NULL,

    fully_refunded BOOLEAN NOT NULL DEFAULT FALSE,
    dispute_lost BOOLEAN NOT NULL DEFAULT FALSE,

    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),

    UNIQUE (stripe_invoice_id, user_id)
);

CREATE INDEX commercial_subscription_payment_history
ON commercial_subscription_payments (
    user_id, paid_at, stripe_invoice_id
);

CREATE TABLE commercial_referral_qualifications (
    redemption_id BIGINT PRIMARY KEY,

    referrer_id BIGINT NOT NULL REFERENCES users(id),
    referred_user_id BIGINT NOT NULL UNIQUE REFERENCES users(id),

    qualifying_invoice_id TEXT NOT NULL UNIQUE,

    programme TEXT NOT NULL
        CHECK (programme IN ('launch', 'permanent')),

    qualified_at TIMESTAMPTZ NOT NULL,

    premium_benefit_ends_at TIMESTAMPTZ,

    points_awarded INTEGER NOT NULL DEFAULT 2
        CHECK (points_awarded = 2),

    revoked_at TIMESTAMPTZ,

    revocation_reason TEXT
        CHECK (revocation_reason IN (
            'full_refund', 'lost_dispute'
        )),

    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),

    FOREIGN KEY (
        redemption_id, referrer_id, referred_user_id
    )
    REFERENCES referral_redemptions (
        id, referrer_id, referred_user_id
    ),

    FOREIGN KEY (
        qualifying_invoice_id, referred_user_id
    )
    REFERENCES commercial_subscription_payments (
        stripe_invoice_id, user_id
    ),

    CHECK (referrer_id <> referred_user_id),

    CHECK (
        (revoked_at IS NULL AND revocation_reason IS NULL)
        OR
        (revoked_at IS NOT NULL
            AND revocation_reason IS NOT NULL
            AND revoked_at >= qualified_at)
    ),

    CHECK (
        premium_benefit_ends_at IS NULL
        OR (
            programme = 'launch'
            AND premium_benefit_ends_at > qualified_at
        )
    )
);

CREATE INDEX commercial_referral_referrer_lookup
ON commercial_referral_qualifications (
    referrer_id, qualified_at
);

CREATE TABLE commercial_referral_discount_rewards (
    id BIGSERIAL PRIMARY KEY,

    redemption_id BIGINT NOT NULL
        REFERENCES referral_redemptions(id),

    beneficiary_user_id BIGINT NOT NULL
        REFERENCES users(id),

    reward_kind TEXT NOT NULL
        CHECK (reward_kind IN ('welcome', 'earned')),

    discount_percentage INTEGER NOT NULL DEFAULT 20
        CHECK (discount_percentage = 20),

    status TEXT NOT NULL DEFAULT 'available'
        CHECK (status IN (
            'available', 'reserved', 'consumed', 'revoked'
        )),

    reservation_key TEXT UNIQUE,

    stripe_invoice_id TEXT UNIQUE,

    reserved_at TIMESTAMPTZ,
    consumed_at TIMESTAMPTZ,
    revoked_at TIMESTAMPTZ,

    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),

    UNIQUE (redemption_id, reward_kind),

    FOREIGN KEY (stripe_invoice_id, beneficiary_user_id)
        REFERENCES commercial_subscription_payments (
            stripe_invoice_id, user_id
        ),

    CHECK (
        reservation_key IS NULL
        OR reservation_key ~ '^[A-Za-z0-9_-]{1,200}$'
    ),

    CHECK (
        (
            status = 'available'
            AND reservation_key IS NULL
            AND stripe_invoice_id IS NULL
            AND reserved_at IS NULL
            AND consumed_at IS NULL
            AND revoked_at IS NULL
        )
        OR
        (
            status = 'reserved'
            AND reservation_key IS NOT NULL
            AND reserved_at IS NOT NULL
            AND stripe_invoice_id IS NULL
            AND consumed_at IS NULL
            AND revoked_at IS NULL
        )
        OR
        (
            status = 'consumed'
            AND reservation_key IS NOT NULL
            AND reserved_at IS NOT NULL
            AND stripe_invoice_id IS NOT NULL
            AND consumed_at IS NOT NULL
            AND revoked_at IS NULL
        )
        OR
        (
            status = 'revoked'
            AND consumed_at IS NULL
            AND stripe_invoice_id IS NULL
            AND revoked_at IS NOT NULL
        )
    ),

    CHECK (
        consumed_at IS NULL
        OR consumed_at >= reserved_at
    )
);

CREATE UNIQUE INDEX commercial_referral_single_welcome
ON commercial_referral_discount_rewards (
    beneficiary_user_id
)
WHERE reward_kind = 'welcome';

CREATE UNIQUE INDEX commercial_referral_pending_reservation
ON commercial_referral_discount_rewards (
    beneficiary_user_id
)
WHERE status = 'reserved';

CREATE INDEX commercial_referral_available_rewards
ON commercial_referral_discount_rewards (
    beneficiary_user_id, reward_kind, created_at, id
)
WHERE status = 'available';

CREATE FUNCTION protect_commercial_referral_reward()
RETURNS TRIGGER
LANGUAGE plpgsql
AS $$
DECLARE
    expected_beneficiary BIGINT;
BEGIN
    IF TG_OP = 'DELETE' THEN
        RAISE EXCEPTION 'Referral reward history cannot be deleted';
    END IF;

    IF TG_OP = 'INSERT' THEN
        IF NEW.status <> 'available' THEN
            RAISE EXCEPTION 'New referral rewards must be available';
        END IF;

        IF NEW.reward_kind = 'welcome' THEN
            SELECT referred_user_id
            INTO expected_beneficiary
            FROM referral_redemptions
            WHERE id = NEW.redemption_id;
        ELSE
            SELECT referrer_id
            INTO expected_beneficiary
            FROM commercial_referral_qualifications
            WHERE redemption_id = NEW.redemption_id
              AND programme = 'permanent'
              AND revoked_at IS NULL;
        END IF;

        IF expected_beneficiary IS NULL
            OR expected_beneficiary <> NEW.beneficiary_user_id THEN
            RAISE EXCEPTION 'Invalid referral reward beneficiary';
        END IF;

        RETURN NEW;
    END IF;

    IF ROW(
        OLD.id,
        OLD.redemption_id,
        OLD.beneficiary_user_id,
        OLD.reward_kind,
        OLD.discount_percentage,
        OLD.created_at
    ) IS DISTINCT FROM ROW(
        NEW.id,
        NEW.redemption_id,
        NEW.beneficiary_user_id,
        NEW.reward_kind,
        NEW.discount_percentage,
        NEW.created_at
    ) THEN
        RAISE EXCEPTION 'Referral reward identity is immutable';
    END IF;

    IF OLD.status IN ('consumed', 'revoked') THEN
        IF NEW IS DISTINCT FROM OLD THEN
            RAISE EXCEPTION 'Terminal referral reward is immutable';
        END IF;

        RETURN NEW;
    END IF;

    IF NOT (
        (OLD.status = 'available'
            AND NEW.status IN ('reserved', 'revoked'))
        OR
        (OLD.status = 'reserved'
            AND NEW.status IN (
                'available', 'consumed', 'revoked'
            ))
    ) THEN
        RAISE EXCEPTION 'Invalid referral reward transition';
    END IF;

    IF OLD.status = 'reserved'
        AND NEW.status IN ('consumed', 'revoked')
        AND (
            NEW.reservation_key IS DISTINCT FROM OLD.reservation_key
            OR NEW.reserved_at IS DISTINCT FROM OLD.reserved_at
        ) THEN
        RAISE EXCEPTION 'Referral reservation binding changed';
    END IF;

    IF NEW.status = 'reserved'
        AND NEW.reward_kind = 'earned'
        AND NOT EXISTS (
            SELECT 1
            FROM commercial_referral_qualifications
            WHERE redemption_id = NEW.redemption_id
              AND programme = 'permanent'
              AND revoked_at IS NULL
        ) THEN
        RAISE EXCEPTION 'Referral qualification is no longer active';
    END IF;

    RETURN NEW;
END;
$$;

CREATE TRIGGER commercial_referral_reward_protection
BEFORE INSERT OR UPDATE OR DELETE
ON commercial_referral_discount_rewards
FOR EACH ROW
EXECUTE FUNCTION protect_commercial_referral_reward();