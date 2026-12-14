BEGIN;
DROP TABLE rag.document_aliases;
DROP INDEX chat.chat_messages_reply_unique;
DROP INDEX chat.chat_messages_client_id_unique;
ALTER TABLE chat.messages
    DROP CONSTRAINT chat_message_reply_same_conversation_fk,
    DROP CONSTRAINT chat_message_conversation_id_unique,
    DROP CONSTRAINT chat_message_turn_metadata_check,
    DROP COLUMN assistant_result,
    DROP COLUMN reply_to_message_id,
    DROP COLUMN client_message_id;
DROP TABLE chat.conversation_states;
COMMIT;
