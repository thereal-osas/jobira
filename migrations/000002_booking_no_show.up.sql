ALTER TABLE bookings
    ADD COLUMN no_show_status VARCHAR(20) NOT NULL DEFAULT 'none',
    ADD COLUMN no_show_reported_by BIGINT NULL,
    ADD COLUMN no_show_reported_at TIMESTAMPTZ NULL,
    ADD COLUMN no_show_reason TEXT NULL,
    ADD COLUMN no_show_response TEXT NULL,
    ADD COLUMN no_show_responded_at TIMESTAMPTZ NULL,
    ADD COLUMN no_show_reviewed_by BIGINT NULL,
    ADD COLUMN no_show_reviewed_at TIMESTAMPTZ NULL,
    ADD COLUMN no_show_review_note TEXT NULL;

ALTER TABLE bookings
    ADD CONSTRAINT bookings_no_show_status_check
    CHECK (
        no_show_status IN (
            'none',
            'reported',
            'disputed',
            'confirmed',
            'rejected'
        )
    );

ALTER TABLE bookings
    ADD CONSTRAINT bookings_no_show_reported_by_fkey
    FOREIGN KEY (no_show_reported_by)
    REFERENCES users(id)
    ON DELETE SET NULL;

ALTER TABLE bookings
    ADD CONSTRAINT bookings_no_show_reviewed_by_fkey
    FOREIGN KEY (no_show_reviewed_by)
    REFERENCES users(id)
    ON DELETE SET NULL;

CREATE INDEX idx_bookings_no_show_status
    ON bookings(no_show_status);

CREATE INDEX idx_bookings_cleaner_no_show
    ON bookings(cleaner_id, no_show_status, no_show_reviewed_at);