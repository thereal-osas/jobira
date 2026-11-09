ALTER TABLE public.jobs
ADD COLUMN reposted_from_job_id BIGINT;

ALTER TABLE public.jobs
ADD CONSTRAINT fk_jobs_reposted_from
FOREIGN KEY (reposted_from_job_id)
REFERENCES public.jobs(id)
ON DELETE SET NULL;

CREATE INDEX idx_jobs_reposted_from
ON public.jobs(reposted_from_job_id);
