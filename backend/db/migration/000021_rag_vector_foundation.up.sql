    CREATE EXTENSION IF NOT EXISTS vector;

CREATE SCHEMA IF NOT EXISTS rag;

CREATE TABLE rag.legal_documents (

    id TEXT PRIMARY KEY, 

    document_number TEXT NOT NULL , 

    title TEXT NOT NULL,

    document_type TEXT NOT NULL, 

    issuer_name text,

    validity_status text NOT NULL DEFAULT 'unknown',

    issued_at date,
    effective_from date,
    effective_to date,

    source_url text,
    source_file text,
    source_sha256 text,

    status_verified_at timestamptz,

    created_at timestamptz NOT NULL DEFAULT now(),
    updated_at timestamptz NOT NULL DEFAULT now(),

    CONSTRAINT legal_documents_id_not_blank_check
        CHECK (char_length(btrim(id)) > 0),

    CONSTRAINT legal_documents_number_not_blank_check
        CHECK (char_length(btrim(document_number)) > 0),

    CONSTRAINT legal_documents_title_not_blank_check
        CHECK (char_length(btrim(title)) > 0),

    CONSTRAINT legal_documents_type_not_blank_check
        CHECK (char_length(btrim(document_type)) > 0),

    CONSTRAINT legal_documents_validity_status_check
        CHECK (
            validity_status IN (
                'not_yet_effective',
                'effective',
                'partially_effective',
                'expired',
                'repealed',
                'unknown'
            )
        ),

    CONSTRAINT legal_documents_effective_period_check
        CHECK (
            effective_to IS NULL
            OR effective_from IS NULL
            OR effective_to >= effective_from
        ),

    CONSTRAINT legal_documents_source_sha256_check
        CHECK (
            source_sha256 IS NULL
            OR char_length(source_sha256) = 64
        )
);

CREATE TABLE rag.document_scopes(
    document_id TEXT NOT NULL
        REFERENCES rag.legal_documents(id)
        ON DELETE CASCADE , 
    
    admin_area_id BIGINT NOT NULL 
        REFERENCES gis.admin_areas(id)
        ON DELETE RESTRICT, 

    applies_to_descendants BOOLEAN NOT NULL DEFAULT true, 

    original_scope_label text , 

    created_at timestamptz NOT NULL DEFAULT now(),
    updated_at timestamptz NOT NULL DEFAULT now(),

    PRIMARY KEY(document_id, admin_area_id) 
)   ;

CREATE Table rag.legal_chunks(
    id TEXT PRIMARY KEY,

    document_id TEXT NOT NULL
        REFERENCES rag.legal_documents(id)
        ON DELETE CASCADE, 

    article_number TEXT,

    article_title TEXT,

    clause_number TEXT,

    point_from TEXT,

    point_to TEXT,

    chunk_type TEXT NOT NULL,

    content TEXT NOT NULL,
    embedding_text text NOT NULL,

    token_count INTEGER NOT NULL,
    content_sha256 TEXT NOT NULL,

    created_at timestamptz NOT NULL DEFAULT now(),
    updated_at timestamptz NOT NULL DEFAULT now(),

    
    CONSTRAINT legal_chunks_id_not_blank_check
        CHECK (char_length(btrim(id)) > 0),

    CONSTRAINT legal_chunks_type_check
        CHECK (
            chunk_type IN (
                'preamble',
                'article',
                'clause',
                'point_group',
                'article_fragment',
                'clause_fragment',
                'point_fragment'
            )
        ),

    CONSTRAINT legal_chunks_content_not_blank_check
        CHECK (char_length(btrim(content)) > 0),

    CONSTRAINT legal_chunks_embedding_text_not_blank_check
        CHECK (char_length(btrim(embedding_text)) > 0),

    CONSTRAINT legal_chunks_token_count_check
        CHECK (token_count > 0),

    CONSTRAINT legal_chunks_content_sha256_check
        CHECK (char_length(content_sha256) = 64)
);

CREATE TABLE rag.chunk_embeddings(
    chunk_id TEXT NOT NULL
        REFERENCES rag.legal_chunks(id)
        ON DELETE CASCADE, 
    
    model_name TEXT NOT NULL,

    model_dimensions INTEGER NOT NULL,

    content_sha256 TEXT NOT NULL,

    embedding vector(1536) NOT NULL,

    embedded_at timestamptz NOT NULL DEFAULT now(),

    PRIMARY KEY (chunk_id, model_name),

    CONSTRAINT chunk_embeddings_model_not_blank_check
        CHECK (char_length(btrim(model_name)) > 0),

    CONSTRAINT chunk_embeddings_dimensions_check
        CHECK (model_dimensions = 1536),

    CONSTRAINT chunk_embeddings_content_sha256_check
        CHECK (char_length(content_sha256) = 64)
);

CREATE INDEX legal_documents_filter_idx
    ON rag.legal_documents(
        validity_status, 
        document_type,
        effective_from,
        effective_to
    );

CREATE INDEX document_scopes_admin_area_idx
    ON rag.document_scopes (admin_area_id, document_id);

CREATE INDEX legal_chunks_document_idx
    ON rag.legal_chunks (
        document_id,
        article_number,
        clause_number
    );

CREATE INDEX chunk_embeddings_cosine_hnsw_idx
    ON rag.chunk_embeddings
    USING hnsw(embedding vector_cosine_ops);

COMMENT ON TABLE rag.legal_documents IS
    'Metadata, nguồn gốc và tình trạng hiệu lực của văn bản pháp lý.';

COMMENT ON TABLE rag.document_scopes IS
    'Phạm vi hành chính áp dụng của văn bản pháp lý.';

COMMENT ON TABLE rag.legal_chunks IS
    'Các đoạn văn bản pháp lý đã được chia theo Điều, Khoản và Điểm.';

COMMENT ON TABLE rag.chunk_embeddings IS
    'Vector embedding theo từng model cho các legal chunk.';