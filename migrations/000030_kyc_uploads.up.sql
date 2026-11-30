CREATE TABLE public.kyc_uploads (
    id BIGSERIAL PRIMARY KEY,

    owner_type TEXT NOT NULL,
    owner_id BIGINT NOT NULL,

    user_id BIGINT NULL
        REFERENCES public.users(id)
        ON DELETE RESTRICT,

    company_id BIGINT NULL
        REFERENCES public.companies(id)
        ON DELETE RESTRICT,

    requested_by BIGINT NOT NULL
        REFERENCES public.users(id)
        ON DELETE RESTRICT,

    object_key TEXT NOT NULL UNIQUE,
    content_type TEXT NOT NULL,
    size_bytes BIGINT NOT NULL,

    version_id TEXT NULL,

    status TEXT NOT NULL DEFAULT 'pending',

    expires_at TIMESTAMPTZ NOT NULL,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),

    CONSTRAINT chk_kyc_uploads_owner
        CHECK (
            (
                owner_type = 'users'
                AND user_id IS NOT NULL
                AND company_id IS NULL
                AND owner_id = user_id
                AND owner_id > 0
            )
            OR
            (
                owner_type = 'companies'
                AND company_id IS NOT NULL
                AND user_id IS NULL
                AND owner_id = company_id
                AND owner_id > 0
            )
        ),

    CONSTRAINT chk_kyc_uploads_status
        CHECK (
            status IN ('pending', 'verified', 'consumed')
        ),

    CONSTRAINT chk_kyc_uploads_size
        CHECK (
            size_bytes > 0
            AND size_bytes <= 10485760
        ),

    CONSTRAINT chk_kyc_uploads_content_type
        CHECK (
            content_type IN (
                'application/pdf',
                'image/jpeg',
                'image/png'
            )
        ),

    CONSTRAINT chk_kyc_uploads_version
        CHECK (
            (
                status = 'pending'
                AND version_id IS NULL
            )
            OR
            (
                status IN ('verified', 'consumed')
                AND version_id IS NOT NULL
                AND length(trim(version_id)) > 0
                AND trim(version_id) <> 'null'
            )
        ),

    CONSTRAINT chk_kyc_uploads_expiry
        CHECK (expires_at > created_at),

    CONSTRAINT chk_kyc_uploads_object_key
        CHECK (
            object_key ~
            '^kyc/(users|companies)/[1-9][0-9]*/[a-f0-9]{32}\.(pdf|jpg|jpeg|png)$'
        ),

    CONSTRAINT chk_kyc_uploads_object_owner
        CHECK (
            split_part(object_key, '/', 2) = owner_type
            AND split_part(object_key, '/', 3) = owner_id::TEXT
        )
);

CREATE INDEX idx_kyc_uploads_owner_status
    ON public.kyc_uploads (
        owner_type,
        owner_id,
        status
    );

CREATE INDEX idx_kyc_uploads_requested_by
    ON public.kyc_uploads (requested_by);

CREATE INDEX idx_kyc_uploads_pending_expiry
    ON public.kyc_uploads (expires_at)
    WHERE status = 'pending';
