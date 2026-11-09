
DROP TABLE IF EXISTS profile_media_moderation_events;

DROP INDEX IF EXISTS idx_profile_media_approved_user;
DROP INDEX IF EXISTS idx_profile_media_moderation_queue;

ALTER TABLE profile_media
DROP CONSTRAINT IF EXISTS profile_media_moderation_attempts_check,
DROP CONSTRAINT IF EXISTS profile_media_moderation_status_check;

ALTER TABLE profile_media
DROP COLUMN IF EXISTS moderation_updated_at,
DROP COLUMN IF EXISTS moderation_attempts,
DROP COLUMN IF EXISTS moderated_by,
DROP COLUMN IF EXISTS moderated_at,
DROP COLUMN IF EXISTS moderation_score,
DROP COLUMN IF EXISTS moderation_reason,
DROP COLUMN IF EXISTS moderation_provider,
DROP COLUMN IF EXISTS moderation_status;


