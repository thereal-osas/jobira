ALTER TABLE profile_media
ADD COLUMN storage_key TEXT;

CREATE UNIQUE INDEX uq_profile_media_storage_key
ON profile_media (storage_key)
WHERE storage_key IS NOT NULL;

ALTER TABLE profile_media
ADD CONSTRAINT profile_media_storage_key_not_blank
CHECK (
    storage_key IS NULL
    OR length(trim(storage_key)) > 0
);
