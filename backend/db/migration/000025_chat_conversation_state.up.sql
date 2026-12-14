BEGIN;
CREATE TABLE chat.conversation_states (
    conversation_id uuid PRIMARY KEY REFERENCES chat.conversations(id) ON DELETE CASCADE,
    version bigint NOT NULL CHECK (version >= 1),
    state jsonb NOT NULL CHECK (jsonb_typeof(state) = 'object'),
    updated_at timestamptz NOT NULL DEFAULT now()
);
ALTER TABLE chat.messages
    ADD COLUMN client_message_id uuid,
    ADD COLUMN reply_to_message_id bigint,
    ADD COLUMN assistant_result jsonb,
    ADD CONSTRAINT chat_message_conversation_id_unique UNIQUE (conversation_id, id),
    ADD CONSTRAINT chat_message_reply_same_conversation_fk
      FOREIGN KEY (conversation_id, reply_to_message_id) REFERENCES chat.messages(conversation_id, id) ON DELETE CASCADE,
    ADD CONSTRAINT chat_message_turn_metadata_check CHECK (
        (client_message_id IS NULL OR role = 'user')
        AND (reply_to_message_id IS NULL OR role = 'assistant')
        AND (assistant_result IS NULL OR (role = 'assistant' AND jsonb_typeof(assistant_result) = 'object'))
    );
CREATE UNIQUE INDEX chat_messages_client_id_unique ON chat.messages (conversation_id, client_message_id) WHERE client_message_id IS NOT NULL;
CREATE UNIQUE INDEX chat_messages_reply_unique ON chat.messages (conversation_id, reply_to_message_id) WHERE reply_to_message_id IS NOT NULL;
CREATE TABLE rag.document_aliases (
    document_id text NOT NULL REFERENCES rag.legal_documents(id) ON DELETE CASCADE,
    alias text NOT NULL,
    normalized_alias text NOT NULL,
    PRIMARY KEY (document_id, normalized_alias)
);
CREATE INDEX rag_document_aliases_lookup_idx ON rag.document_aliases (normalized_alias);
INSERT INTO rag.document_aliases (document_id, alias, normalized_alias)
SELECT d.id, a.label, public.unaccent(lower(a.label))
FROM rag.legal_documents d
CROSS JOIN (VALUES ('Luật Quy hoạch'), ('Luật Quy hoạch 2025'), ('Luật số 112')) a(label)
WHERE split_part(upper(btrim(d.document_number)), ' ', 1) = '112/2025/QH15'
ON CONFLICT DO NOTHING;
COMMIT;
