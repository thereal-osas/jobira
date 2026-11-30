ALTER TABLE public.verification_requests
    ADD COLUMN kyc_upload_id BIGINT NULL;

ALTER TABLE public.verification_requests
    ADD CONSTRAINT fk_verification_requests_kyc_upload
    FOREIGN KEY (kyc_upload_id)
    REFERENCES public.kyc_uploads(id)
    ON DELETE RESTRICT;

CREATE UNIQUE INDEX uq_verification_requests_kyc_upload_id
    ON public.verification_requests (kyc_upload_id)
    WHERE kyc_upload_id IS NOT NULL;
