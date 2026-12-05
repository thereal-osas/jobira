BEGIN;

DO $$
BEGIN
    IF EXISTS (
        SELECT 1 FROM company_paid_seat_entitlements
    ) THEN
        RAISE EXCEPTION
            'Cannot remove existing paid seat entitlements';
    END IF;

    IF EXISTS (
        SELECT 1
        FROM company_seat_prices
        WHERE is_active
           OR stripe_price_id IS NOT NULL
    ) THEN
        RAISE EXCEPTION
            'Cannot remove configured Stripe seat prices';
    END IF;
END $$;

DROP TABLE company_paid_seat_entitlements;
DROP TABLE company_seat_prices;

COMMIT;