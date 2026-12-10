DROP INDEX IF EXISTS public.idx_jobs_client_idempotency;

ALTER TABLE public.jobs
DROP COLUMN IF EXISTS idempotency_key;
