-- Mỗi scope cần ID riêng vì admin_area_id có thể NULL đối với toàn quốc.
ALTER TABLE rag.document_scopes
    ADD COLUMN id bigint GENERATED ALWAYS AS IDENTITY;

ALTER TABLE rag.document_scopes
    DROP CONSTRAINT document_scopes_pkey;

ALTER TABLE rag.document_scopes
    ADD CONSTRAINT document_scopes_pkey
    PRIMARY KEY (id);

ALTER TABLE rag.document_scopes
    ADD COLUMN scope_kind text NOT NULL
    DEFAULT 'administrative_area';

ALTER TABLE rag.document_scopes
    ALTER COLUMN admin_area_id DROP NOT NULL;

ALTER TABLE rag.document_scopes
    ADD CONSTRAINT document_scopes_kind_check
    CHECK (
        (
            scope_kind = 'national'
            AND admin_area_id IS NULL
            AND applies_to_descendants = true
        )
        OR
        (
            scope_kind = 'administrative_area'
            AND admin_area_id IS NOT NULL
        )
    );

-- NULLS NOT DISTINCT bảo đảm mỗi văn bản chỉ có một scope national.
-- PostgreSQL 16 hỗ trợ cú pháp này.
ALTER TABLE rag.document_scopes
    ADD CONSTRAINT document_scopes_identity_unique
    UNIQUE NULLS NOT DISTINCT (
        document_id,
        scope_kind,
        admin_area_id
    );

CREATE INDEX document_scopes_kind_idx
    ON rag.document_scopes (
        scope_kind,
        document_id
    );