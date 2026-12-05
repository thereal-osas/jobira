ALTER TABLE users
ADD COLUMN account_family TEXT;

ALTER TABLE users
ADD CONSTRAINT users_account_family_check
CHECK (
    account_family IS NULL
    OR account_family IN (
        'solo',
        'duo',
        'small_team',
        'company',
        'recruiter',
        'household',
        'business_client'
    )
);
