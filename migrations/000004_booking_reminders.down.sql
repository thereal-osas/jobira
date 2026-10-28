DROP INDEX IF EXISTS idx_bookings_reminder_2h_pending;
DROP INDEX IF EXISTS idx_bookings_reminder_24h_pending;

ALTER TABLE bookings
    DROP COLUMN IF EXISTS reminder_2h_sent_at,
    DROP COLUMN IF EXISTS reminder_24h_sent_at;