ALTER TABLE applications
    ADD COLUMN viewed_at TIMESTAMPTZ NULL;

CREATE INDEX idx_applications_viewed_at
    ON applications(viewed_at);