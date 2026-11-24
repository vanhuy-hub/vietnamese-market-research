DROP INDEX IF EXISTS users_registration_id_unique_idx;

ALTER TABLE users
    DROP COLUMN IF EXISTS registration_id;
