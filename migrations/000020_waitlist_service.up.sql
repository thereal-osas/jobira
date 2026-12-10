-- What the person does or is looking for: "cleaning", "housekeeping",
-- "property_agent", or their own words when none of the listed services fit.
-- Free text so new professions don't need a migration.
ALTER TABLE waitlist_signups
    ADD COLUMN IF NOT EXISTS service VARCHAR(60) NOT NULL DEFAULT '';
