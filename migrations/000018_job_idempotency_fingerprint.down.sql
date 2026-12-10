
DROP INDEX IF EXISTS public.idx_jobs_idempotency_request_hash;

ALTER TABLE public.jobs
DROP COLUMN IF EXISTS idempotency_request_hash;
