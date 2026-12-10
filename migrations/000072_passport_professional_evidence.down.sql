DO $$
BEGIN
    IF EXISTS (SELECT 1 FROM passport_experience_verifications)
       OR EXISTS (SELECT 1 FROM passport_professional_references)
    THEN
        RAISE EXCEPTION 'Cannot remove populated passport evidence tables';
    END IF;
END
$$;

DROP TABLE passport_professional_references;
DROP TABLE passport_experience_verifications;