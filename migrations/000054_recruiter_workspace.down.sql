DO $$
BEGIN
    IF EXISTS (
        SELECT 1
        FROM public.companies
        WHERE account_type = 'recruiter'
    ) THEN
        RAISE EXCEPTION
            'Cannot remove recruiter workspace support while recruiter workspaces exist';
    END IF;
END
$$;

ALTER TABLE public.companies
DROP CONSTRAINT companies_account_type_check;

ALTER TABLE public.companies
ADD CONSTRAINT companies_account_type_check
CHECK (
    account_type IN (
        'duo',
        'small_team',
        'company'
    )
);