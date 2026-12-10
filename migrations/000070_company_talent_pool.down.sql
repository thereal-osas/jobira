DO $$
BEGIN
    IF EXISTS (SELECT 1 FROM company_talent_pool) THEN
        RAISE EXCEPTION
            'Cannot remove populated company talent pool';
    END IF;
END $$;

DROP TABLE company_talent_pool;