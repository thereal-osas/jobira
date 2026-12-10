CREATE TABLE property_profiles (
    id BIGSERIAL PRIMARY KEY,

    owner_user_id BIGINT NOT NULL
        REFERENCES users(id) ON DELETE CASCADE,

    company_id BIGINT NULL
        REFERENCES companies(id) ON DELETE CASCADE,

    name VARCHAR(150) NOT NULL,
    property_type VARCHAR(40) NOT NULL,

    address_line_1 TEXT NOT NULL,
    address_line_2 TEXT NULL,
    city VARCHAR(120) NOT NULL,
    postcode VARCHAR(20) NOT NULL,

    bedrooms INTEGER NULL,
    bathrooms INTEGER NULL,

    access_instructions TEXT NULL,
    cleaning_instructions TEXT NULL,

    is_active BOOLEAN NOT NULL DEFAULT TRUE,

    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),

    CONSTRAINT property_profiles_name_check
        CHECK (LENGTH(BTRIM(name)) > 0),

    CONSTRAINT property_profiles_type_check
        CHECK (property_type IN (
            'flat',
            'house',
            'airbnb',
            'office',
            'commercial',
            'other'
        )),

    CONSTRAINT property_profiles_bedrooms_check
        CHECK (bedrooms IS NULL OR bedrooms BETWEEN 0 AND 100),

    CONSTRAINT property_profiles_bathrooms_check
        CHECK (bathrooms IS NULL OR bathrooms BETWEEN 0 AND 100)
);

CREATE INDEX idx_property_profiles_owner
    ON property_profiles(owner_user_id, is_active);

CREATE INDEX idx_property_profiles_company
    ON property_profiles(company_id, is_active)
    WHERE company_id IS NOT NULL;

ALTER TABLE jobs
    ADD COLUMN property_id BIGINT NULL
    REFERENCES property_profiles(id) ON DELETE SET NULL;

CREATE INDEX idx_jobs_property
    ON jobs(property_id)
    WHERE property_id IS NOT NULL;

ALTER TABLE bookings
    ADD COLUMN property_id BIGINT NULL
    REFERENCES property_profiles(id) ON DELETE SET NULL;

CREATE INDEX idx_bookings_property
    ON bookings(property_id)
    WHERE property_id IS NOT NULL;

ALTER TABLE booking_recurring_series
    ADD COLUMN property_id BIGINT NULL
    REFERENCES property_profiles(id) ON DELETE SET NULL;

CREATE INDEX idx_recurring_series_property
    ON booking_recurring_series(property_id)
    WHERE property_id IS NOT NULL;
