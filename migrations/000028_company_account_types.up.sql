
ALTER TABLE public.companies
ADD COLUMN account_type VARCHAR(30);

ALTER TABLE public.companies
ADD CONSTRAINT companies_account_type_check
CHECK (
    account_type IN (
        'duo',
        'small_team',
        'company'
    )
);
