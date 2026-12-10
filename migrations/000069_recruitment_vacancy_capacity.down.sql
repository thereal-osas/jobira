DROP TRIGGER recruitment_vacancy_acceptance_guard ON applications;
DROP TRIGGER recruitment_vacancy_capacity_guard ON jobs;

DROP FUNCTION enforce_recruitment_vacancy();
DROP FUNCTION protect_recruitment_vacancy_capacity();

DO $$
BEGIN
    IF EXISTS (
        SELECT 1 FROM jobs
        WHERE vacancy_count > 1
    ) THEN
        RAISE EXCEPTION
            'Cannot remove vacancy capacity while multi-vacancy listings exist';
    END IF;
END $$;

ALTER TABLE jobs
DROP CONSTRAINT jobs_vacancy_recruitment_only;

ALTER TABLE jobs
DROP CONSTRAINT jobs_vacancy_count_positive;

ALTER TABLE jobs
DROP COLUMN vacancy_count;