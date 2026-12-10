ALTER TABLE public.jobs
ADD COLUMN idempotency_key VARCHAR(128);

CREATE UNIQUE INDEX idx_jobs_client_idempotency
ON public.jobs (client_id, idempotency_key)
WHERE idempotency_key IS NOT NULL;
