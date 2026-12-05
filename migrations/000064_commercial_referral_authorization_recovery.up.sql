ALTER TABLE commercial_referral_payment_authorizations
DROP CONSTRAINT commercial_referral_payment_authorizations_reward_id_key;

CREATE UNIQUE INDEX commercial_referral_auth_live_reward
ON commercial_referral_payment_authorizations(reward_id)
WHERE status IN (
    'reserved',
    'coupon_created',
    'submitted',
    'paid'
);

CREATE INDEX commercial_referral_auth_expired_lookup
ON commercial_referral_payment_authorizations(
    authorization_expires_at,
    user_id
)
WHERE status IN (
    'reserved',
    'coupon_created',
    'submitted'
);