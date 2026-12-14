-- name: CreateOwnedChatConversation :one
INSERT INTO chat.conversations (user_id)
SELECT id FROM public.users WHERE id=sqlc.arg(user_id)::uuid AND status='active'
RETURNING id::text AS id, title, updated_at;

-- name: GetOwnedChatState :one
SELECT coalesce(s.version, 0)::bigint AS version, coalesce(s.state, '{}'::jsonb)::jsonb AS state
FROM chat.conversations c JOIN public.users u ON u.id=c.user_id AND u.status='active'
LEFT JOIN chat.conversation_states s ON s.conversation_id=c.id
WHERE c.id=sqlc.arg(conversation_id)::uuid AND c.user_id=sqlc.arg(user_id)::uuid;

-- name: LockOwnedChatConversation :one
SELECT c.id FROM chat.conversations c JOIN public.users u ON u.id=c.user_id AND u.status='active'
WHERE c.id=sqlc.arg(conversation_id)::uuid AND c.user_id=sqlc.arg(user_id)::uuid
FOR UPDATE OF c;

-- name: GetCompletedChatTurn :one
SELECT request.id AS user_message_id, request.content, reply.id AS assistant_message_id,
       coalesce(reply.assistant_result, '{}'::jsonb)::jsonb AS result
FROM chat.messages request
JOIN chat.messages reply ON reply.conversation_id=request.conversation_id AND reply.reply_to_message_id=request.id
JOIN chat.conversations c ON c.id=request.conversation_id
JOIN public.users u ON u.id=c.user_id AND u.status='active'
WHERE c.id=sqlc.arg(conversation_id)::uuid AND c.user_id=sqlc.arg(user_id)::uuid
  AND request.client_message_id=sqlc.arg(client_message_id)::uuid;

-- name: InsertChatUserTurn :one
INSERT INTO chat.messages (conversation_id, role, content, client_message_id)
VALUES (sqlc.arg(conversation_id)::uuid, 'user', sqlc.arg(content)::text, sqlc.arg(client_message_id)::uuid)
RETURNING id;

-- name: InsertChatAssistantTurn :one
INSERT INTO chat.messages (conversation_id, role, content, reply_to_message_id, citations, assistant_result)
VALUES (sqlc.arg(conversation_id)::uuid, 'assistant', sqlc.arg(content)::text,
        sqlc.arg(reply_to_message_id)::bigint, sqlc.arg(citations)::jsonb, sqlc.arg(assistant_result)::jsonb)
RETURNING id;

-- name: SaveChatConversationState :exec
INSERT INTO chat.conversation_states (conversation_id, version, state)
VALUES (sqlc.arg(conversation_id)::uuid, sqlc.arg(state_version)::bigint, sqlc.arg(state)::jsonb)
ON CONFLICT (conversation_id) DO UPDATE
SET version=excluded.version, state=excluded.state, updated_at=now();

-- name: TouchChatConversation :exec
UPDATE chat.conversations SET updated_at=now() WHERE id=sqlc.arg(conversation_id)::uuid;

-- name: GetOwnedChatUserTurn :one
SELECT m.id, m.content
FROM chat.messages m JOIN chat.conversations c ON c.id = m.conversation_id
JOIN public.users u ON u.id = c.user_id AND u.status = 'active'
WHERE m.conversation_id = sqlc.arg(conversation_id)::uuid
  AND c.user_id = sqlc.arg(user_id)::uuid
  AND m.client_message_id = sqlc.arg(client_message_id)::uuid AND m.role = 'user';
