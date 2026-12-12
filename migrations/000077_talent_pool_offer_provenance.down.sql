BEGIN;

LOCK TABLE job_invitations, applications
    IN ACCESS EXCLUSIVE MODE;

DO $$
BEGIN
    IF EXISTS (
        SELECT 1 FROM job_invitations
        WHERE talent_pool_entry_id IS NOT NULL
    ) OR EXISTS (
        SELECT 1 FROM applications
        WHERE talent_pool_entry_id IS NOT NULL
    ) THEN
        RAISE EXCEPTION
            'Cannot remove existing Talent Pool offer provenance';
    END IF;
END;
$$;

DROP TRIGGER application_talent_pool_provenance_guard
    ON applications;

DROP TRIGGER job_invitation_talent_pool_provenance_guard
    ON job_invitations;

DROP FUNCTION prevent_talent_pool_provenance_change();

DROP INDEX idx_applications_talent_pool_entry;
DROP INDEX idx_job_invitations_talent_pool_entry;

ALTER TABLE applications
    DROP COLUMN talent_pool_entry_id;

ALTER TABLE job_invitations
    DROP COLUMN talent_pool_entry_id;

COMMIT;