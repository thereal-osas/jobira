ALTER TABLE jobs
ADD COLUMN company_id BIGINT NULL;

ALTER TABLE jobs
ADD CONSTRAINT jobs_company_id_fkey
FOREIGN KEY (company_id)
REFERENCES companies(id)
ON DELETE SET NULL;

CREATE INDEX idx_jobs_company_id
ON jobs(company_id);
