BEGIN;

ALTER TABLE dealflow_negotiations
DROP CONSTRAINT dealflow_accepted_offer_fk;

DROP TABLE dealflow_offers;

DROP TABLE dealflow_negotiations;

COMMIT;