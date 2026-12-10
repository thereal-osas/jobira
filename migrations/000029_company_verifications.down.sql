DO $$
BEGIN
    IF EXISTS (
        SELECT 1
        FROM public.verification_requests
        WHERE company_id IS NOT NULL
    ) THEN
        RAISE EXCEPTION
            'Cannot roll back company verifications: company-owned verification records exist';
    END IF;
END
$$;

DROP INDEX IF EXISTS public.idx_verification_requests_company_type_status;

ALTER TABLE public.verification_requests
    DROP CONSTRAINT IF EXISTS chk_verification_requests_owner,
    DROP CONSTRAINT IF EXISTS fk_verification_requests_submitter,
    DROP CONSTRAINT IF EXISTS fk_verification_requests_company;

ALTER TABLE public.verification_requests
    ALTER COLUMN user_id SET NOT NULL;

ALTER TABLE public.verification_requests
    DROP COLUMN IF EXISTS submitted_by,
    DROP COLUMN IF EXISTS company_id;