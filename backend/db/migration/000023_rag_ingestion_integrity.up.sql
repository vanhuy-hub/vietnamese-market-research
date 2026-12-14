ALTER TABLE rag.legal_documents
    ADD COLUMN ingestion_status text NOT NULL DEFAULT 'ready',
    ADD COLUMN ingestion_started_at timestamptz,
    ADD COLUMN ingestion_completed_at timestamptz,
    ADD COLUMN ingestion_error text;

-- Document mới phải đi qua importer trước khi được tìm kiếm.
ALTER TABLE rag.legal_documents
    ALTER COLUMN ingestion_status SET DEFAULT 'pending';

ALTER TABLE rag.legal_documents
    ADD CONSTRAINT legal_documents_ingestion_status_check
    CHECK (
        ingestion_status IN ('pending', 'ready', 'failed')
    );

ALTER TABLE rag.legal_chunks
    ADD COLUMN page_from integer,
    ADD COLUMN page_to integer;

ALTER TABLE rag.legal_chunks
    ADD CONSTRAINT legal_chunks_page_range_check
    CHECK (
        (
            page_from IS NULL
            AND page_to IS NULL
        )
        OR
        (
            page_from > 0
            AND page_to >= page_from
        )
    );

ALTER TABLE rag.chunk_embeddings
    ADD COLUMN embedding_input_sha256 text,
    ADD COLUMN embedding_recipe_version text;

ALTER TABLE rag.chunk_embeddings
    ADD CONSTRAINT chunk_embeddings_input_sha256_check
    CHECK (
        embedding_input_sha256 IS NULL
        OR char_length(embedding_input_sha256) = 64
    );

CREATE INDEX legal_documents_ready_idx
    ON rag.legal_documents (id)
    WHERE ingestion_status = 'ready';

COMMENT ON COLUMN rag.legal_documents.ingestion_status IS
    'pending: đang import; ready: được phép tìm kiếm; failed: lần import gần nhất thất bại.';

COMMENT ON COLUMN rag.chunk_embeddings.embedding_input_sha256 IS
    'SHA-256 của toàn bộ embedding recipe: version, model, dimensions và exact input.';