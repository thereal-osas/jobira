ALTER TABLE users
DROP CONSTRAINT users_account_family_check;

ALTER TABLE users
DROP COLUMN account_family;
