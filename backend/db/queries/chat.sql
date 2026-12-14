-- name: ListChatConversations :many
SELECT c.id::text AS id, c.title, c.updated_at
FROM chat.conversations AS c
JOIN public.users AS u ON u.id = c.user_id AND u.status = 'active'
WHERE c.user_id = sqlc.arg(user_id)::uuid
ORDER BY c.updated_at DESC, c.id DESC
LIMIT sqlc.arg(page_size)::integer
OFFSET sqlc.arg(page_offset)::integer;

-- name: GetOwnedChatConversation :one
SELECT c.id::text AS id, c.title, c.updated_at
FROM chat.conversations AS c
JOIN public.users AS u ON u.id = c.user_id AND u.status = 'active'
WHERE c.id = sqlc.arg(conversation_id)::uuid
  AND c.user_id = sqlc.arg(user_id)::uuid;

-- name: ListOwnedChatMessages :many
SELECT m.id, m.role, m.content, m.citations, m.created_at
FROM chat.messages AS m
JOIN chat.conversations AS c ON c.id = m.conversation_id
JOIN public.users AS u ON u.id = c.user_id AND u.status = 'active'
WHERE m.conversation_id = sqlc.arg(conversation_id)::uuid
  AND c.user_id = sqlc.arg(user_id)::uuid
  AND (sqlc.narg(before_id)::bigint IS NULL OR m.id < sqlc.narg(before_id)::bigint)
ORDER BY m.id DESC
LIMIT sqlc.arg(page_size)::integer;
