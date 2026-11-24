ALTER TABLE users
    ADD COLUMN registration_id uuid;

CREATE UNIQUE INDEX users_registration_id_unique_idx
    ON users (registration_id)
    WHERE registration_id IS NOT NULL;
