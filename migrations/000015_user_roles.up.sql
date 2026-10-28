UPDATE users
SET role = 'client'
WHERE role = 'user';

ALTER TABLE users
    ALTER COLUMN role SET DEFAULT 'client';

ALTER TABLE users
    ADD CONSTRAINT users_valid_role
    CHECK (role IN ('client', 'cleaner', 'admin'));
