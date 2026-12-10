ALTER TABLE bookings
ADD COLUMN hiring_company_id BIGINT
    REFERENCES companies(id) ON DELETE SET NULL,
ADD COLUMN provider_company_id BIGINT
    REFERENCES companies(id) ON DELETE SET NULL;

CREATE INDEX idx_bookings_hiring_company
ON bookings(hiring_company_id)
WHERE hiring_company_id IS NOT NULL;

CREATE INDEX idx_bookings_provider_company
ON bookings(provider_company_id)
WHERE provider_company_id IS NOT NULL;
