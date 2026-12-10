ALTER TABLE bookings
DROP CONSTRAINT IF EXISTS bookings_cleaner_no_overlap;

ALTER TABLE bookings
DROP CONSTRAINT IF EXISTS bookings_schedule_range_valid;

-- Keep btree_gist installed because other database objects
-- may depend on the extension.
