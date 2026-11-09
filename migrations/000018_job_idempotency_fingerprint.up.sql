
ALTER TABLE public.jobs
ADD COLUMN idempotency_request_hash VARCHAR(64);

CREATE INDEX idx_jobs_idempotency_request_hash
ON public.jobs (idempotency_request_hash)
WHERE idempotency_request_hash IS NOT NULL;
