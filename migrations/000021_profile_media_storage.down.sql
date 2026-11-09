ALTER TABLE profile_media
DROP CONSTRAINT IF EXISTS profile_media_storage_key_not_blank;

DROP INDEX IF EXISTS uq_profile_media_storage_key;

ALTER TABLE profile_media
DROP COLUMN IF EXISTS storage_key;
