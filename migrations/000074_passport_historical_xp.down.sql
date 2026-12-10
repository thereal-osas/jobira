DO $$
BEGIN
    IF EXISTS (
        SELECT 1 FROM passport_historical_xp
    ) OR EXISTS (
        SELECT 1 FROM passport_historical_xp_events
    ) THEN
        RAISE EXCEPTION
            'Cannot remove populated historical XP records';
    END IF;
END
$$;

DROP TABLE passport_historical_xp_events;
DROP TABLE passport_historical_xp;