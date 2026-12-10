DROP INDEX IF EXISTS idx_bookings_provider_company;
DROP INDEX IF EXISTS idx_bookings_hiring_company;

ALTER TABLE bookings
DROP COLUMN IF EXISTS provider_company_id,
DROP COLUMN IF EXISTS hiring_company_id;

