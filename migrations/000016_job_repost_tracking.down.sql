DROP INDEX IF EXISTS public.idx_jobs_reposted_from;

ALTER TABLE public.jobs
DROP CONSTRAINT IF EXISTS fk_jobs_reposted_from;

ALTER TABLE public.jobs
DROP COLUMN IF EXISTS reposted_from_job_id;
