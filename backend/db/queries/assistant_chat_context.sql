-- name: ListRecentOwnedChatQuestions :many
SELECT previous.content
FROM chat.conversations AS c
JOIN public.users AS u ON u.id = c.user_id AND u.status = 'active'
JOIN chat.messages AS current
    ON current.conversation_id = c.id
   AND current.client_message_id = sqlc.arg(client_message_id)::uuid
   AND current.role = 'user'
JOIN chat.messages AS previous
    ON previous.conversation_id = c.id AND previous.role = 'user' AND previous.id < current.id
JOIN chat.messages AS answer
    ON answer.conversation_id = c.id AND answer.reply_to_message_id = previous.id
WHERE c.id = sqlc.arg(conversation_id)::uuid AND c.user_id = sqlc.arg(user_id)::uuid
  AND answer.id < current.id
  AND answer.assistant_result->>'status' IN ('answered','partial_answer','answered_from_evidence')
ORDER BY previous.id DESC
LIMIT 4;
