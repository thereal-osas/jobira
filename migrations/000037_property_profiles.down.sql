DROP INDEX IF EXISTS idx_recurring_series_property;

ALTER TABLE booking_recurring_series
    DROP COLUMN IF EXISTS property_id;

DROP INDEX IF EXISTS idx_bookings_property;

ALTER TABLE bookings
    DROP COLUMN IF EXISTS property_id;

DROP INDEX IF EXISTS idx_jobs_property;

ALTER TABLE jobs
    DROP COLUMN IF EXISTS property_id;

DROP INDEX IF EXISTS idx_property_profiles_company;
DROP INDEX IF EXISTS idx_property_profiles_owner;

DROP TABLE IF EXISTS property_profiles;
