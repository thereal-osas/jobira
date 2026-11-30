ALTER TABLE public.verification_requests
    DROP CONSTRAINT IF EXISTS chk_verification_requests_personal_submitter;

ALTER TABLE public.verification_requests
    ALTER COLUMN submitted_by DROP NOT NULL;
