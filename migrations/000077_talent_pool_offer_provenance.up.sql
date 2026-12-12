BEGIN;

ALTER TABLE job_invitations
    ADD COLUMN talent_pool_entry_id bigint NULL
    REFERENCES company_talent_pool(id)
    ON DELETE RESTRICT;

ALTER TABLE applications
    ADD COLUMN talent_pool_entry_id bigint NULL
    REFERENCES company_talent_pool(id)
    ON DELETE RESTRICT;

CREATE INDEX idx_job_invitations_talent_pool_entry
    ON job_invitations(talent_pool_entry_id)
    WHERE talent_pool_entry_id IS NOT NULL;

CREATE INDEX idx_applications_talent_pool_entry
    ON applications(talent_pool_entry_id)
    WHERE talent_pool_entry_id IS NOT NULL;

CREATE FUNCTION prevent_talent_pool_provenance_change()
RETURNS trigger
LANGUAGE plpgsql
AS $$
BEGIN
    IF NEW.talent_pool_entry_id
       IS DISTINCT FROM OLD.talent_pool_entry_id THEN
        RAISE EXCEPTION 'Talent Pool provenance is immutable'
            USING ERRCODE = '23514';
    END IF;

    RETURN NEW;
END;
$$;

CREATE TRIGGER job_invitation_talent_pool_provenance_guard
BEFORE UPDATE OF talent_pool_entry_id ON job_invitations
FOR EACH ROW
EXECUTE FUNCTION prevent_talent_pool_provenance_change();

CREATE TRIGGER application_talent_pool_provenance_guard
BEFORE UPDATE OF talent_pool_entry_id ON applications
FOR EACH ROW
EXECUTE FUNCTION prevent_talent_pool_provenance_change();

COMMIT;