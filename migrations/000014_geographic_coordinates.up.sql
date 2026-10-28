ALTER TABLE cleaner_profiles
    ADD COLUMN latitude DOUBLE PRECISION,
    ADD COLUMN longitude DOUBLE PRECISION;

ALTER TABLE jobs
    ADD COLUMN latitude DOUBLE PRECISION,
    ADD COLUMN longitude DOUBLE PRECISION;

ALTER TABLE cleaner_available_now
    ADD COLUMN latitude DOUBLE PRECISION,
    ADD COLUMN longitude DOUBLE PRECISION;

ALTER TABLE cleaner_profiles
    ADD CONSTRAINT cleaner_profiles_coordinates_valid
    CHECK (
        (latitude IS NULL AND longitude IS NULL)
        OR
        (latitude BETWEEN -90 AND 90
         AND longitude BETWEEN -180 AND 180)
    );

ALTER TABLE jobs
    ADD CONSTRAINT jobs_coordinates_valid
    CHECK (
        (latitude IS NULL AND longitude IS NULL)
        OR
        (latitude BETWEEN -90 AND 90
         AND longitude BETWEEN -180 AND 180)
    );

ALTER TABLE cleaner_available_now
    ADD CONSTRAINT cleaner_available_now_coordinates_valid
    CHECK (
        (latitude IS NULL AND longitude IS NULL)
        OR
        (latitude BETWEEN -90 AND 90
         AND longitude BETWEEN -180 AND 180)
    );
