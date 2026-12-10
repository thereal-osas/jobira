
ALTER TABLE public.companies
DROP CONSTRAINT IF EXISTS companies_account_type_check;

ALTER TABLE public.companies
DROP COLUMN IF EXISTS account_type;
