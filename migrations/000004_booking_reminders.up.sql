ALTER TABLE bookings
    ADD COLUMN reminder_24h_sent_at TIMESTAMPTZ NULL,
    ADD COLUMN reminder_2h_sent_at TIMESTAMPTZ NULL;

CREATE INDEX idx_bookings_reminder_24h_pending
    ON bookings (scheduled_at)
    WHERE status = 'confirmed'
      AND reminder_24h_sent_at IS NULL;

CREATE INDEX idx_bookings_reminder_2h_pending
    ON bookings (scheduled_at)
    WHERE status = 'confirmed'
      AND reminder_2h_sent_at IS NULL;