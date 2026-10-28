DROP INDEX IF EXISTS idx_bookings_cleaner_no_show;
DROP INDEX IF EXISTS idx_bookings_no_show_status;

ALTER TABLE bookings
    DROP CONSTRAINT IF EXISTS bookings_no_show_reviewed_by_fkey,
    DROP CONSTRAINT IF EXISTS bookings_no_show_reported_by_fkey,
    DROP CONSTRAINT IF EXISTS bookings_no_show_status_check;

ALTER TABLE bookings
    DROP COLUMN IF EXISTS no_show_review_note,
    DROP COLUMN IF EXISTS no_show_reviewed_at,
    DROP COLUMN IF EXISTS no_show_reviewed_by,
    DROP COLUMN IF EXISTS no_show_responded_at,
    DROP COLUMN IF EXISTS no_show_response,
    DROP COLUMN IF EXISTS no_show_reason,
    DROP COLUMN IF EXISTS no_show_reported_at,
    DROP COLUMN IF EXISTS no_show_reported_by,
    DROP COLUMN IF EXISTS no_show_status;