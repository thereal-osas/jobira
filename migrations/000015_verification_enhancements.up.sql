ALTER TABLE public.verification_requests
    ADD COLUMN expires_at TIMESTAMP NULL,
    ADD COLUMN verification_method TEXT NULL,
    ADD COLUMN evidence_reference TEXT NULL;

CREATE INDEX idx_verification_requests_user_type_status
    ON public.verification_requests (
        user_id,
        verification_type,
        status
    );

CREATE INDEX idx_verification_requests_expires_at
    ON public.verification_requests (expires_at)
    WHERE expires_at IS NOT NULL;
    