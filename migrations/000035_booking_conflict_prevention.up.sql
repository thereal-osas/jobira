CREATE EXTENSION IF NOT EXISTS btree_gist;

ALTER TABLE bookings
ADD CONSTRAINT bookings_schedule_range_valid
CHECK (
    scheduled_at IS NULL
    OR scheduled_end_at IS NULL
    OR scheduled_end_at > scheduled_at
);

ALTER TABLE bookings
ADD CONSTRAINT bookings_cleaner_no_overlap
EXCLUDE USING gist (
    cleaner_id WITH =,
    tstzrange(
        scheduled_at,
        scheduled_end_at,
        '[)'
    ) WITH &&
)
WHERE (
    status IN ('confirmed', 'in_progress')
    AND scheduled_at IS NOT NULL
    AND scheduled_end_at IS NOT NULL
);
