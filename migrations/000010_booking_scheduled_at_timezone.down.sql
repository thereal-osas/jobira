DO $$
BEGIN
    IF EXISTS (
        SELECT 1
        FROM information_schema.columns
        WHERE table_schema = 'public'
          AND table_name = 'bookings'
          AND column_name = 'scheduled_at'
          AND data_type = 'timestamp with time zone'
    ) THEN
        ALTER TABLE bookings
            ALTER COLUMN scheduled_at TYPE TIMESTAMP WITHOUT TIME ZONE
            USING scheduled_at AT TIME ZONE 'UTC';
    END IF;
END
$$;
