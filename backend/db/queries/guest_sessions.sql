-- name: CreateGuestSession :one
INSERT INTO guest_sessions (
    token_hash,
    idle_expires_at,
    absolute_expires_at
)
VALUES (
    sqlc.arg(token_hash),
    sqlc.arg(idle_expires_at),
    sqlc.arg(absolute_expires_at)
)
RETURNING
    id,
    token_hash,
    last_seen_at,
    idle_expires_at,
    absolute_expires_at,
    revoked_at,
    converted_user_id,
    created_at;

-- name: GetActiveGuestSessionByTokenHash :one
SELECT
    id,
    token_hash,
    last_seen_at,
    idle_expires_at,
    absolute_expires_at,
    revoked_at,
    converted_user_id,
    created_at
FROM guest_sessions
WHERE token_hash = sqlc.arg(token_hash)
  AND revoked_at IS NULL
  AND idle_expires_at > now()
  AND absolute_expires_at > now()
LIMIT 1;

-- name: TouchGuestSession :one
UPDATE guest_sessions
SET
    last_seen_at = now(),
    idle_expires_at = LEAST(
        sqlc.arg(idle_expires_at),
        absolute_expires_at
    )
WHERE id = sqlc.arg(session_id)
  AND revoked_at IS NULL
  AND absolute_expires_at > now()
RETURNING
    id,
    token_hash,
    last_seen_at,
    idle_expires_at,
    absolute_expires_at,
    revoked_at,
    converted_user_id,
    created_at;

-- name: ConvertGuestSession :one
UPDATE guest_sessions
SET
    revoked_at = now(),
    converted_user_id = sqlc.arg(user_id)
WHERE id = sqlc.arg(session_id)
  AND revoked_at IS NULL
RETURNING
    id,
    token_hash,
    last_seen_at,
    idle_expires_at,
    absolute_expires_at,
    revoked_at,
    converted_user_id,
    created_at;

-- name: GetGuestSessionByTokenHashForUpdate :one
SELECT
    id,
    token_hash,
    last_seen_at,
    idle_expires_at,
    absolute_expires_at,
    revoked_at,
    converted_user_id,
    created_at
FROM guest_sessions
WHERE token_hash = sqlc.arg(token_hash)
LIMIT 1
FOR UPDATE;

-- name: RevokeGuestSession :execrows
UPDATE guest_sessions
SET revoked_at = now()
WHERE id = sqlc.arg(session_id)
  AND revoked_at IS NULL;

-- name: DeleteExpiredGuestSessions :execrows
DELETE FROM guest_sessions
WHERE
    absolute_expires_at < now() - interval '30 days'
    OR revoked_at < now() - interval '30 days';