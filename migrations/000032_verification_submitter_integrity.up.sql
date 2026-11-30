ALTER TABLE public.verification_requests
    ALTER COLUMN submitted_by SET NOT NULL;

ALTER TABLE public.verification_requests
    ADD CONSTRAINT chk_verification_requests_personal_submitter
    CHECK (
        user_id IS NULL
        OR submitted_by = user_id
    );
