DO $$
BEGIN
    IF EXISTS (SELECT 1 FROM company_seat_purchases) THEN
        RAISE EXCEPTION
            'Cannot remove company seat purchase history';
    END IF;
END $$;

DROP TABLE company_seat_purchases;