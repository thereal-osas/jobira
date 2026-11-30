BEGIN;

CREATE TABLE admin_audit_logs (
    id BIGSERIAL PRIMARY KEY,

    admin_user_id BIGINT NOT NULL
        CHECK (admin_user_id > 0),

    action TEXT NOT NULL
        CHECK (btrim(action) <> ''),

    target_type TEXT NOT NULL
        CHECK (btrim(target_type) <> ''),

    target_id BIGINT NOT NULL
        CHECK (target_id > 0),

    reason TEXT NOT NULL DEFAULT ''
        CHECK (char_length(reason) <= 2000),

    previous_state JSONB NOT NULL DEFAULT '{}'::jsonb
        CHECK (jsonb_typeof(previous_state) = 'object'),

    new_state JSONB NOT NULL DEFAULT '{}'::jsonb
        CHECK (jsonb_typeof(new_state) = 'object'),

    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE INDEX idx_admin_audit_created
    ON admin_audit_logs (created_at DESC, id DESC);

CREATE INDEX idx_admin_audit_actor
    ON admin_audit_logs (
        admin_user_id, created_at DESC, id DESC
    );

CREATE INDEX idx_admin_audit_target
    ON admin_audit_logs (
        target_type, target_id, created_at DESC, id DESC
    );

CREATE INDEX idx_admin_audit_action
    ON admin_audit_logs (
        action, created_at DESC, id DESC
    );

COMMIT;