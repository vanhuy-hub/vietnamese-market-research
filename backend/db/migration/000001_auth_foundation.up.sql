CREATE EXTENSION IF NOT EXISTS pgcrypto;

CREATE TYPE user_role AS ENUM (
    'customer',
    'admin'
);

CREATE TYPE account_status AS ENUM (
    'active',
    'inactive',
    'suspended'
);

CREATE TABLE users (
    id uuid PRIMARY KEY DEFAULT gen_random_uuid(),

    email text NOT NULL,
    password_hash text NOT NULL,

    full_name text NOT NULL,
    phone text,

    role user_role NOT NULL DEFAULT 'customer',
    status account_status NOT NULL DEFAULT 'active',

    email_verified_at timestamptz NOT NULL,
    profile_completed_at timestamptz,
    last_login_at timestamptz,

    created_at timestamptz NOT NULL DEFAULT now(),
    updated_at timestamptz NOT NULL DEFAULT now(),

    CONSTRAINT users_email_length_check
        CHECK (char_length(email) BETWEEN 3 AND 320),

    CONSTRAINT users_email_normalized_check
        CHECK (email = lower(btrim(email))),

    CONSTRAINT users_password_hash_not_blank_check
        CHECK (char_length(btrim(password_hash)) > 0),

    CONSTRAINT users_full_name_length_check
        CHECK (char_length(btrim(full_name)) BETWEEN 1 AND 120),

    CONSTRAINT users_phone_not_blank_check
        CHECK (phone IS NULL OR char_length(btrim(phone)) > 0),

    CONSTRAINT users_profile_completed_after_creation_check
        CHECK (
            profile_completed_at IS NULL
            OR profile_completed_at >= created_at
        ),

    CONSTRAINT users_last_login_after_creation_check
        CHECK (
            last_login_at IS NULL
            OR last_login_at >= created_at
        )
);

CREATE UNIQUE INDEX users_email_lower_unique_idx
    ON users (lower(email));

CREATE UNIQUE INDEX users_phone_unique_idx
    ON users (phone)
    WHERE phone IS NOT NULL;

CREATE INDEX users_role_status_idx
    ON users (role, status);

CREATE TABLE refresh_sessions (
    id uuid PRIMARY KEY DEFAULT gen_random_uuid(),

    user_id uuid NOT NULL
        REFERENCES users(id)
        ON DELETE CASCADE,

    family_id uuid NOT NULL,

    token_hash bytea NOT NULL UNIQUE,

    user_agent_hash bytea,
    ip_hash bytea,

    expires_at timestamptz NOT NULL,
    last_used_at timestamptz,

    revoked_at timestamptz,
    revoke_reason text,

    replaced_by_session_id uuid
        REFERENCES refresh_sessions(id)
        ON DELETE SET NULL,

    created_at timestamptz NOT NULL DEFAULT now(),

    CONSTRAINT refresh_sessions_token_hash_length_check
        CHECK (octet_length(token_hash) = 32),

    CONSTRAINT refresh_sessions_user_agent_hash_length_check
        CHECK (
            user_agent_hash IS NULL
            OR octet_length(user_agent_hash) = 32
        ),

    CONSTRAINT refresh_sessions_ip_hash_length_check
        CHECK (
            ip_hash IS NULL
            OR octet_length(ip_hash) = 32
        ),

    CONSTRAINT refresh_sessions_expiry_check
        CHECK (expires_at > created_at),

    CONSTRAINT refresh_sessions_last_used_check
        CHECK (
            last_used_at IS NULL
            OR last_used_at >= created_at
        ),

    CONSTRAINT refresh_sessions_revoked_at_check
        CHECK (
            revoked_at IS NULL
            OR revoked_at >= created_at
        )
);

CREATE INDEX refresh_sessions_user_idx
    ON refresh_sessions (user_id, created_at DESC);

CREATE INDEX refresh_sessions_active_user_idx
    ON refresh_sessions (user_id, expires_at DESC)
    WHERE revoked_at IS NULL;

CREATE INDEX refresh_sessions_active_family_idx
    ON refresh_sessions (family_id)
    WHERE revoked_at IS NULL;

CREATE INDEX refresh_sessions_expiry_idx
    ON refresh_sessions (expires_at);

CREATE TABLE guest_sessions (
    id uuid PRIMARY KEY DEFAULT gen_random_uuid(),

    token_hash bytea NOT NULL UNIQUE,

    last_seen_at timestamptz NOT NULL DEFAULT now(),
    idle_expires_at timestamptz NOT NULL,
    absolute_expires_at timestamptz NOT NULL,

    revoked_at timestamptz,

    converted_user_id uuid
        REFERENCES users(id)
        ON DELETE SET NULL,

    created_at timestamptz NOT NULL DEFAULT now(),

    CONSTRAINT guest_sessions_token_hash_length_check
        CHECK (octet_length(token_hash) = 32),

    CONSTRAINT guest_sessions_last_seen_check
        CHECK (last_seen_at >= created_at),

    CONSTRAINT guest_sessions_idle_expiry_check
        CHECK (idle_expires_at > created_at),

    CONSTRAINT guest_sessions_absolute_expiry_check
        CHECK (absolute_expires_at > created_at),

    CONSTRAINT guest_sessions_expiry_order_check
        CHECK (idle_expires_at <= absolute_expires_at),

    CONSTRAINT guest_sessions_revoked_at_check
        CHECK (
            revoked_at IS NULL
            OR revoked_at >= created_at
        )
);

CREATE INDEX guest_sessions_active_expiry_idx
    ON guest_sessions (idle_expires_at, absolute_expires_at)
    WHERE revoked_at IS NULL;

CREATE INDEX guest_sessions_converted_user_idx
    ON guest_sessions (converted_user_id)
    WHERE converted_user_id IS NOT NULL;