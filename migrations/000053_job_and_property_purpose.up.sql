ALTER TABLE public.jobs
    ADD COLUMN job_purpose TEXT;

ALTER TABLE public.jobs
    ADD CONSTRAINT jobs_job_purpose_check
    CHECK (
        job_purpose IS NULL
        OR job_purpose IN (
            'personal_cleaning',
            'rental_cleaning',
            'airbnb_cleaning',
            'commercial_cleaning',
            'recruitment'
        )
    );

ALTER TABLE public.jobs
    ADD CONSTRAINT jobs_listing_purpose_check
    CHECK (
        job_purpose IS NULL
        OR (
            job_purpose = 'recruitment'
            AND listing_type = 'job'
            AND listing_type IS NOT NULL
        )
        OR (
            job_purpose <> 'recruitment'
            AND listing_type = 'shift'
            AND listing_type IS NOT NULL
        )
    );

ALTER TABLE public.property_profiles
    ADD COLUMN property_purpose TEXT;

ALTER TABLE public.property_profiles
    ADD CONSTRAINT property_profiles_purpose_check
    CHECK (
        property_purpose IS NULL
        OR property_purpose IN (
            'personal_cleaning',
            'rental_cleaning',
            'airbnb_cleaning',
            'commercial_cleaning'
        )
    );