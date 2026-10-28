ALTER TABLE cleaner_available_now
    DROP CONSTRAINT cleaner_available_now_coordinates_valid;

ALTER TABLE jobs
    DROP CONSTRAINT jobs_coordinates_valid;

ALTER TABLE cleaner_profiles
    DROP CONSTRAINT cleaner_profiles_coordinates_valid;

ALTER TABLE cleaner_available_now
    DROP COLUMN latitude,
    DROP COLUMN longitude;

ALTER TABLE jobs
    DROP COLUMN latitude,
    DROP COLUMN longitude;

ALTER TABLE cleaner_profiles
    DROP COLUMN latitude,
    DROP COLUMN longitude;
