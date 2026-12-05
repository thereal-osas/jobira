ALTER TABLE jobs
ADD COLUMN vacancy_count INTEGER NOT NULL DEFAULT 1;

UPDATE jobs j
SET vacancy_count = GREATEST(
    1,
    (
        SELECT COUNT(DISTINCT a.id)::integer
        FROM applications a
        WHERE a.job_id = j.id
        AND (
            a.status IN ('accepted', 'completed')
            OR EXISTS (
                SELECT 1
                FROM recruitment_hiring_outcomes h
                WHERE h.application_id = a.id
                AND h.status = 'confirmed'
            )
        )
    )
)
WHERE j.job_purpose = 'recruitment'
AND j.listing_type = 'job';

ALTER TABLE jobs
ADD CONSTRAINT jobs_vacancy_count_positive
CHECK (vacancy_count >= 1);

ALTER TABLE jobs
ADD CONSTRAINT jobs_vacancy_recruitment_only
CHECK (
    vacancy_count = 1
    OR (
        job_purpose IS NOT NULL
        AND job_purpose = 'recruitment'
        AND listing_type = 'job'
    )
);

CREATE FUNCTION enforce_recruitment_vacancy()
RETURNS trigger
LANGUAGE plpgsql
AS $$
DECLARE
    target_job jobs%ROWTYPE;
    filled INTEGER;
BEGIN
    IF NEW.status <> 'accepted' THEN
        RETURN NEW;
    END IF;

    IF TG_OP = 'UPDATE' THEN
        IF OLD.status = 'accepted'
           AND OLD.job_id = NEW.job_id THEN
            RETURN NEW;
        END IF;
    END IF;

    SELECT *
    INTO target_job
    FROM jobs
    WHERE id = NEW.job_id
    FOR UPDATE;

    IF NOT FOUND THEN
        RETURN NEW;
    END IF;

    IF target_job.job_purpose IS DISTINCT FROM 'recruitment'
       OR target_job.listing_type <> 'job' THEN
        RETURN NEW;
    END IF;

    IF target_job.status <> 'open' THEN
        RAISE EXCEPTION 'Recruitment listing is not open'
            USING ERRCODE = '23514',
            CONSTRAINT = 'recruitment_vacancy_available';
    END IF;

    SELECT COUNT(DISTINCT a.id)::integer
    INTO filled
    FROM applications a
    WHERE a.job_id = NEW.job_id
    AND a.id IS DISTINCT FROM NEW.id
    AND (
        a.status IN ('accepted', 'completed')
        OR EXISTS (
            SELECT 1
            FROM recruitment_hiring_outcomes h
            WHERE h.application_id = a.id
            AND h.status = 'confirmed'
        )
    );

    IF filled >= target_job.vacancy_count THEN
        RAISE EXCEPTION 'Recruitment vacancy capacity reached'
            USING ERRCODE = '23514',
            CONSTRAINT = 'recruitment_vacancy_available';
    END IF;

    IF filled + 1 = target_job.vacancy_count THEN
        UPDATE jobs
        SET status = 'closed',
            updated_at = CURRENT_TIMESTAMP AT TIME ZONE 'UTC'
        WHERE id = NEW.job_id;
    END IF;

    RETURN NEW;
END;
$$;

CREATE TRIGGER recruitment_vacancy_acceptance_guard
BEFORE INSERT OR UPDATE OF status, job_id
ON applications
FOR EACH ROW
EXECUTE FUNCTION enforce_recruitment_vacancy();

CREATE FUNCTION protect_recruitment_vacancy_capacity()
RETURNS trigger
LANGUAGE plpgsql
AS $$
DECLARE
    filled INTEGER;
BEGIN
    IF OLD.job_purpose IS DISTINCT FROM 'recruitment'
       AND NEW.job_purpose IS DISTINCT FROM 'recruitment' THEN
        RETURN NEW;
    END IF;

    SELECT COUNT(DISTINCT a.id)::integer
    INTO filled
    FROM applications a
    WHERE a.job_id = OLD.id
    AND (
        a.status IN ('accepted', 'completed')
        OR EXISTS (
            SELECT 1
            FROM recruitment_hiring_outcomes h
            WHERE h.application_id = a.id
            AND h.status = 'confirmed'
        )
    );

    IF NEW.vacancy_count < filled THEN
        RAISE EXCEPTION 'Capacity cannot be below filled vacancies'
            USING ERRCODE = '23514',
            CONSTRAINT = 'recruitment_vacancy_available';
    END IF;

    IF NEW.job_purpose IS DISTINCT FROM OLD.job_purpose
       AND filled > 0 THEN
        RAISE EXCEPTION 'Cannot change purpose after recruitment acceptance'
            USING ERRCODE = '23514';
    END IF;

    IF NEW.status = 'open'
       AND filled >= NEW.vacancy_count THEN
        RAISE EXCEPTION 'Cannot open a full recruitment listing'
            USING ERRCODE = '23514',
            CONSTRAINT = 'recruitment_vacancy_available';
    END IF;

    RETURN NEW;
END;
$$;

CREATE TRIGGER recruitment_vacancy_capacity_guard
BEFORE UPDATE OF vacancy_count, status, job_purpose, listing_type
ON jobs
FOR EACH ROW
EXECUTE FUNCTION protect_recruitment_vacancy_capacity();
