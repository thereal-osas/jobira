DROP INDEX IF EXISTS idx_bookings_recurring_series;

ALTER TABLE bookings
DROP COLUMN IF EXISTS recurring_series_id;

DROP TABLE IF EXISTS booking_recurring_series;
