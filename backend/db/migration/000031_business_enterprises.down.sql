BEGIN;

-- Protect imported data. Rollback requires an intentional backup/data migration.
DO $$
BEGIN
    IF EXISTS (SELECT 1 FROM business.enterprise_locations)
       OR EXISTS (SELECT 1 FROM business.enterprises) THEN
        RAISE EXCEPTION 'Cannot roll back 000031: enterprise data exists';
    END IF;
END;
$$;

DROP TABLE business.enterprise_locations;
DROP TABLE business.enterprises;
DROP SCHEMA business;

COMMIT;
