DROP INDEX IF EXISTS public.idx_verification_requests_expires_at;

DROP INDEX IF EXISTS public.idx_verification_requests_user_type_status;

ALTER TABLE public.verification_requests
    DROP COLUMN IF EXISTS evidence_reference,
    DROP COLUMN IF EXISTS verification_method,
    DROP COLUMN IF EXISTS expires_at;