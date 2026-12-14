-- name: InsertLegalDocumentNameAliases :execrows
WITH normalized AS (
    SELECT candidate.alias, candidate.position,
        btrim(regexp_replace(public.unaccent(lower(candidate.alias)), '[^a-z0-9]+', ' ', 'g')) AS normalized_alias
    FROM unnest(sqlc.arg(aliases)::text[]) WITH ORDINALITY AS candidate(alias, position)
), first_match AS (
    SELECT DISTINCT ON (normalized_alias) alias, normalized_alias
    FROM normalized
    WHERE normalized_alias <> ''
    ORDER BY normalized_alias, position
)
INSERT INTO rag.document_aliases(document_id, alias, normalized_alias)
SELECT sqlc.arg(document_id)::text, alias, normalized_alias FROM first_match
ON CONFLICT (document_id, normalized_alias) DO NOTHING;

-- name: ListReadyLegalDocumentsForAliasBackfill :many
SELECT id, document_number, title, document_type
FROM rag.legal_documents
WHERE ingestion_status = 'ready'
ORDER BY id
FOR SHARE;