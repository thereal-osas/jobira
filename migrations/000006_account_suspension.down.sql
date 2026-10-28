ALTER TABLE users
    DROP CONSTRAINT IF EXISTS users_suspended_by_fkey,
    DROP CONSTRAINT IF EXISTS users_valid_account_status,
    DROP COLUMN IF EXISTS suspended_at,
    DROP COLUMN IF EXISTS suspended_by,
    DROP COLUMN IF EXISTS suspension_reason,
    DROP COLUMN IF EXISTS account_status;
