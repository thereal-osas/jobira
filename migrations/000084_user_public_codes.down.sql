DROP INDEX IF EXISTS users_public_code_key;

ALTER TABLE users DROP COLUMN IF EXISTS public_code;

DROP FUNCTION IF EXISTS generate_public_code();
