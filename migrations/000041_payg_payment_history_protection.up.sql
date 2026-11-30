BEGIN;

ALTER TABLE public.job_posting_payments
    DROP CONSTRAINT job_posting_payments_job_id_fkey,
    ADD CONSTRAINT job_posting_payments_job_id_fkey
        FOREIGN KEY (job_id)
        REFERENCES public.jobs(id)
        ON DELETE RESTRICT;

ALTER TABLE public.job_posting_payments
    DROP CONSTRAINT job_posting_payments_user_id_fkey,
    ADD CONSTRAINT job_posting_payments_user_id_fkey
        FOREIGN KEY (user_id)
        REFERENCES public.users(id)
        ON DELETE RESTRICT;

COMMIT;