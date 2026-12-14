-- Schema cũ không biểu diễn được national scope.
DELETE FROM rag.document_scopes
WHERE scope_kind = 'national';

DROP INDEX IF EXISTS rag.document_scopes_kind_idx;

ALTER TABLE rag.document_scopes
    DROP CONSTRAINT document_scopes_identity_unique;

ALTER TABLE rag.document_scopes
    DROP CONSTRAINT document_scopes_kind_check;

ALTER TABLE rag.document_scopes
    DROP CONSTRAINT document_scopes_pkey;

ALTER TABLE rag.document_scopes
    ALTER COLUMN admin_area_id SET NOT NULL;

ALTER TABLE rag.document_scopes
    DROP COLUMN scope_kind;

ALTER TABLE rag.document_scopes
    DROP COLUMN id;

ALTER TABLE rag.document_scopes
    ADD CONSTRAINT document_scopes_pkey
    PRIMARY KEY (document_id, admin_area_id);