DO $$
BEGIN
    IF EXISTS (
        SELECT 1 FROM public.jobs
        WHERE job_purpose IS NOT NULL
    ) OR EXISTS (
        SELECT 1 FROM public.property_profiles
        WHERE property_purpose IS NOT NULL
    ) THEN
        RAISE EXCEPTION
            'Downgrade would discard classified purpose information';
    END IF;
END;
$$;

ALTER TABLE public.property_profiles
    DROP CONSTRAINT property_profiles_purpose_check;

ALTER TABLE public.property_profiles
    DROP COLUMN property_purpose;

ALTER TABLE public.jobs
    DROP CONSTRAINT jobs_listing_purpose_check;

ALTER TABLE public.jobs
    DROP CONSTRAINT jobs_job_purpose_check;

ALTER TABLE public.jobs
    DROP COLUMN job_purpose;