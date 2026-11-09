
-- Track the original S3 upload used to create each media record.
ALTER TABLE profile_media
ADD COLUMN source_upload_key TEXT;

-- Prevent the same pending upload from being registered twice.
CREATE UNIQUE INDEX uq_profile_media_source_upload_key
ON profile_media (source_upload_key)
WHERE source_upload_key IS NOT NULL;

-- Prevent empty upload identities.
ALTER TABLE profile_media
ADD CONSTRAINT profile_media_source_upload_key_not_blank
CHECK (
    source_upload_key IS NULL
    OR length(trim(source_upload_key)) > 0
);

