DO $$
BEGIN
    IF EXISTS (
        SELECT 1
        FROM public.account_family_migration_evidence
    ) THEN
        RAISE EXCEPTION
            'Automatic downgrade would discard account classification evidence';
    END IF;
END;
$$;

DROP TABLE public.account_family_migration_evidence;