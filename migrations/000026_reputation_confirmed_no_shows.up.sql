ALTER TABLE public.cleaner_reputation
ADD COLUMN IF NOT EXISTS confirmed_no_shows integer NOT NULL DEFAULT 0;
