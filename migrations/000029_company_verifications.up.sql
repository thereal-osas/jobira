ALTER TABLE public.verification_requests
    ADD COLUMN company_id BIGINT NULL,
    ADD COLUMN submitted_by BIGINT NULL;

UPDATE public.verification_requests
SET submitted_by = user_id
WHERE submitted_by IS NULL;

ALTER TABLE public.verification_requests
    ALTER COLUMN user_id DROP NOT NULL;

ALTER TABLE public.verification_requests
    ADD CONSTRAINT fk_verification_requests_company
        FOREIGN KEY (company_id)
        REFERENCES public.companies(id)
        ON DELETE RESTRICT,
    ADD CONSTRAINT fk_verification_requests_submitter
        FOREIGN KEY (submitted_by)
        REFERENCES public.users(id),
    ADD CONSTRAINT chk_verification_requests_owner
        CHECK (
            (user_id IS NOT NULL AND company_id IS NULL)
            OR
            (user_id IS NULL AND company_id IS NOT NULL)
        );

CREATE INDEX idx_verification_requests_company_type_status
    ON public.verification_requests (
        company_id,
        verification_type,
        status
    )
    WHERE company_id IS NOT NULL;