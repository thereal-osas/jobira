DROP INDEX IF EXISTS public.uq_verification_requests_kyc_upload_id;

ALTER TABLE public.verification_requests
    DROP CONSTRAINT IF EXISTS fk_verification_requests_kyc_upload;

ALTER TABLE public.verification_requests
    DROP COLUMN IF EXISTS kyc_upload_id;
