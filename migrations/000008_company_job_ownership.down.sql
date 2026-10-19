DROP INDEX IF EXISTS idx_jobs_company_id;

ALTER TABLE jobs
DROP CONSTRAINT IF EXISTS jobs_company_id_fkey;

ALTER TABLE jobs
DROP COLUMN IF EXISTS company_id;