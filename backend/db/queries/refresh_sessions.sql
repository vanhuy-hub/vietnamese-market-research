
-- name: CreateRefreshSession :one
INSERT INTO refresh_sessions (
    user_id,
    family_id,
    token_hash,
    user_agent_hash,
    ip_hash,
    expires_at
)
VALUES (
    sqlc.arg(user_id),
    sqlc.arg(family_id),
    sqlc.arg(token_hash),
    sqlc.narg(user_agent_hash)::bytea,
    sqlc.narg(ip_hash)::bytea,
    sqlc.arg(expires_at)
)
RETURNING
    id,
    user_id,
    family_id,
    token_hash,
    user_agent_hash,
    ip_hash,
    expires_at,
    last_used_at,
    revoked_at,
    revoke_reason,
    replaced_by_session_id,
    created_at;


-- name: GetRefreshSessionByTokenHashForUpdate :one
SELECT
    id,
    user_id,
    family_id,
    token_hash,
    user_agent_hash,
    ip_hash,
    expires_at,
    last_used_at,
    revoked_at,
    revoke_reason,
    replaced_by_session_id,
    created_at
FROM refresh_sessions
WHERE token_hash = sqlc.arg(token_hash)
LIMIT 1
FOR UPDATE;

-- name: MarkRefreshSessionRotated :one
UPDATE refresh_sessions
SET
    last_used_at = now(),
    revoked_at = now(),
    revoke_reason = 'rotated',
    replaced_by_session_id = sqlc.arg(replaced_by_session_id)
WHERE id = sqlc.arg(session_id)
  AND revoked_at IS NULL
RETURNING
    id,
    user_id,
    family_id,
    token_hash,
    user_agent_hash,
    ip_hash,
    expires_at,
    last_used_at,
    revoked_at,
    revoke_reason,
    replaced_by_session_id,
    created_at;

-- name: DeleteOldRefreshSessions :execrows
DELETE FROM refresh_sessions
WHERE
    expires_at < now() - interval '30 days'
    OR revoked_at < now() - interval '30 days';


-- name: RevokeRefreshSessionFamily :execrows
UPDATE refresh_sessions
SET
    revoked_at = now(),
    revoke_reason = sqlc.arg(revoke_reason)
WHERE family_id = sqlc.arg(family_id)
  AND revoked_at IS NULL;

