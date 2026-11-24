-- name: CreateUser :one
INSERT INTO users (
    registration_id,
    email,
    password_hash,
    full_name,
    phone,
    email_verified_at
)
VALUES (
    sqlc.arg(registration_id),
    lower(btrim(sqlc.arg(email)::text)),
    sqlc.arg(password_hash)::text,
    btrim(sqlc.arg(full_name)::text),
    NULLIF(btrim(sqlc.narg(phone)::text), ''),
    now()
)
RETURNING
    id,
    email,
    password_hash,
    full_name,
    phone,
    role,
    status,
    email_verified_at,
    profile_completed_at,
    last_login_at,
    created_at,
    updated_at,
    registration_id;

-- name: GetUserByEmail :one
SELECT
    id,
    email,
    password_hash,
    full_name,
    phone,
    role,
    status,
    email_verified_at,
    profile_completed_at,
    last_login_at,
    created_at,
    updated_at,
    registration_id
FROM users
WHERE lower(email) = lower(btrim(sqlc.arg(email)::text))
LIMIT 1;

-- name: GetUserByRegistrationID :one
SELECT
    id,
    email,
    password_hash,
    full_name,
    phone,
    role,
    status,
    email_verified_at,
    profile_completed_at,
    last_login_at,
    created_at,
    updated_at,
    registration_id
FROM users
WHERE registration_id = sqlc.arg(registration_id)
LIMIT 1;

-- name: GetUserByID :one
SELECT
    id,
    email,
    full_name,
    phone,
    role,
    status,
    email_verified_at,
    profile_completed_at,
    last_login_at,
    created_at,
    updated_at
FROM users
WHERE id = sqlc.arg(user_id)
LIMIT 1;

-- name: UserExistsByEmail :one
SELECT EXISTS (
    SELECT 1
    FROM users
    WHERE lower(email) = lower(btrim(sqlc.arg(email)::text))
);

-- name: UpdateUserLastLogin :one
UPDATE users
    SET 
        last_login_at = now()
    WHERE 
        id = sqlc.arg(user_id)
RETURNING
    id,
    email,
    password_hash,
    full_name,
    phone,
    role,
    status,
    email_verified_at,
    profile_completed_at,
    last_login_at,
    created_at,
    updated_at,
    registration_id;


-- name: UserExistsByPhone :one
SELECT EXISTS (
    SELECT 1
    FROM users
    WHERE phone = btrim(sqlc.arg(phone)::text)
);

-- name: GetUserByIDForAuth :one
SELECT
    id,
    email,
    password_hash,
    full_name,
    phone,
    role,
    status,
    email_verified_at,
    profile_completed_at,
    last_login_at,
    created_at,
    updated_at,
    registration_id
FROM users
WHERE id = sqlc.arg(user_id)
LIMIT 1
FOR SHARE;