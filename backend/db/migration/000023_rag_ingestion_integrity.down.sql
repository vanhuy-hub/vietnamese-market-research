DROP INDEX IF EXISTS rag.legal_documents_ready_idx;

ALTER TABLE rag.chunk_embeddings
    DROP CONSTRAINT IF EXISTS chunk_embeddings_input_sha256_check,
    DROP COLUMN IF EXISTS embedding_recipe_version,
    DROP COLUMN IF EXISTS embedding_input_sha256;

ALTER TABLE rag.legal_chunks
    DROP CONSTRAINT IF EXISTS legal_chunks_page_range_check,
    DROP COLUMN IF EXISTS page_to,
    DROP COLUMN IF EXISTS page_from;

ALTER TABLE rag.legal_documents
    DROP CONSTRAINT IF EXISTS legal_documents_ingestion_status_check,
    DROP COLUMN IF EXISTS ingestion_error,
    DROP COLUMN IF EXISTS ingestion_completed_at,
    DROP COLUMN IF EXISTS ingestion_started_at,
    DROP COLUMN IF EXISTS ingestion_status;