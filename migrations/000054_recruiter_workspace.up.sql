ALTER TABLE public.companies
DROP CONSTRAINT companies_account_type_check;

ALTER TABLE public.companies
ADD CONSTRAINT companies_account_type_check
CHECK (
    account_type IN (
        'duo',
        'small_team',
        'company',
        'recruiter'
    )
);