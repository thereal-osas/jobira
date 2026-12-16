-- A short, memorable ID for every account, e.g. JB-7KQ4M. Cleaners share it
-- with clients instead of the database number. The alphabet leaves out
-- 0, O, 1, I and L so the code is easy to read out and type.
CREATE OR REPLACE FUNCTION generate_public_code() RETURNS text
LANGUAGE plpgsql VOLATILE AS $$
DECLARE
    alphabet constant text := '23456789ABCDEFGHJKMNPQRSTUVWXYZ';
    candidate text;
BEGIN
    LOOP
        candidate := 'JB-';
        FOR i IN 1..5 LOOP
            candidate := candidate || substr(alphabet, 1 + floor(random() * length(alphabet))::int, 1);
        END LOOP;

        EXIT WHEN NOT EXISTS (SELECT 1 FROM users WHERE public_code = candidate);
    END LOOP;

    RETURN candidate;
END
$$;

ALTER TABLE users ADD COLUMN IF NOT EXISTS public_code text;

-- One row at a time, so each new code can see the ones before it.
DO $$
DECLARE
    user_row record;
BEGIN
    FOR user_row IN SELECT id FROM users WHERE public_code IS NULL ORDER BY id LOOP
        UPDATE users SET public_code = generate_public_code() WHERE id = user_row.id;
    END LOOP;
END
$$;

ALTER TABLE users ALTER COLUMN public_code SET DEFAULT generate_public_code();
ALTER TABLE users ALTER COLUMN public_code SET NOT NULL;

CREATE UNIQUE INDEX IF NOT EXISTS users_public_code_key ON users (public_code);
