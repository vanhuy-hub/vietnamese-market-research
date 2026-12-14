BEGIN;

CREATE SCHEMA chat;

CREATE TABLE chat.conversations (
    id uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    user_id uuid NOT NULL
        REFERENCES public.users(id) ON DELETE CASCADE,
    title text NOT NULL DEFAULT 'Cuộc trò chuyện mới',
    created_at timestamptz NOT NULL DEFAULT now(),
    updated_at timestamptz NOT NULL DEFAULT now(),

    CONSTRAINT conversations_title_check
        CHECK (char_length(btrim(title)) BETWEEN 1 AND 160)
);

CREATE INDEX conversations_user_recent_idx
    ON chat.conversations (user_id, updated_at DESC, id DESC);

CREATE TABLE chat.messages (
    id bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    conversation_id uuid NOT NULL
        REFERENCES chat.conversations(id) ON DELETE CASCADE,
    role text NOT NULL,
    content text NOT NULL,
    citations jsonb NOT NULL DEFAULT '[]'::jsonb,
    created_at timestamptz NOT NULL DEFAULT now(),

    CONSTRAINT messages_role_check
        CHECK (role IN ('user', 'assistant')),
    CONSTRAINT messages_content_check
        CHECK (char_length(btrim(content)) > 0),
    CONSTRAINT messages_citations_check
        CHECK (
            jsonb_typeof(citations) = 'array'
            AND (role = 'assistant' OR citations = '[]'::jsonb)
        )
);

CREATE INDEX messages_conversation_order_idx
    ON chat.messages (conversation_id, id);

COMMIT;
