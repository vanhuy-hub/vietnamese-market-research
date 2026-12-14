DROP INDEX IF EXISTS rag.chunk_embeddings_cosine_hnsw_idx; 
DROP INDEX IF EXISTS rag.legal_chunks_document_idx;

DROP INDEX IF EXISTS rag.document_scopes_admin_area_idx;

DROP INDEX IF EXISTS rag.legal_documents_filter_idx;


DROP TABLE IF EXISTS rag.chunk_embeddings;

DROP TABLE IF EXISTS rag.legal_chunks;

DROP TABLE IF EXISTS rag.document_scopes;

DROP TABLE IF EXISTS rag.legal_documents;

DROP SCHEMA IF EXISTS rag;
