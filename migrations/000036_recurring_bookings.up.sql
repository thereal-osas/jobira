CREATE TABLE booking_recurring_series (
    id BIGSERIAL PRIMARY KEY,

    client_id BIGINT NOT NULL REFERENCES users(id),
    cleaner_id BIGINT NOT NULL REFERENCES users(id),
    job_id BIGINT NOT NULL REFERENCES jobs(id),

    application_id BIGINT NULL REFERENCES applications(id),

    frequency VARCHAR(20) NOT NULL,
    timezone VARCHAR(100) NOT NULL DEFAULT 'Europe/London',

    local_start_time TIME NOT NULL,
    duration_minutes INTEGER NOT NULL,

    starts_on DATE NOT NULL,
    ends_on DATE NOT NULL,

    status VARCHAR(20) NOT NULL DEFAULT 'active',

    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),

    CONSTRAINT booking_recurring_series_frequency_check
        CHECK (frequency IN ('weekly', 'fortnightly')),

    CONSTRAINT booking_recurring_series_duration_check
        CHECK (duration_minutes BETWEEN 30 AND 480),

    CONSTRAINT booking_recurring_series_dates_check
        CHECK (ends_on >= starts_on),

    CONSTRAINT booking_recurring_series_status_check
        CHECK (status IN ('active', 'cancelled', 'completed'))
);

ALTER TABLE bookings
ADD COLUMN recurring_series_id BIGINT NULL
REFERENCES booking_recurring_series(id)
ON DELETE SET NULL;

CREATE INDEX idx_booking_recurring_series_client
ON booking_recurring_series(client_id, status);

CREATE INDEX idx_booking_recurring_series_cleaner
ON booking_recurring_series(cleaner_id, status);

CREATE INDEX idx_bookings_recurring_series
ON bookings(recurring_series_id)
WHERE recurring_series_id IS NOT NULL;
